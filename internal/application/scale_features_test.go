package application

import (
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMultiSampleEvidenceAndPersistedManifest(t *testing.T) {
	directory := t.TempDir()
	repo, err := journalrepo.New(directory)
	if err != nil {
		t.Fatal(err)
	}
	service := New(repo)
	matrix := &domain.ResponsibilityMatrix{SamplingHandoff: []string{"custodian"}, Pretreatment: []string{"chemist"}, Measurement: []string{"analyst"}}
	c, err := service.Create(CreateRequest{CaseID: " multi ", RequestID: "create", ActorID: "custodian", SiteContext: " site ", DatingObjective: " objective ", SampleIDs: []string{" B ", "A"}, Operators: []string{"analyst", "custodian", "chemist"}, ResponsibilityMatrix: matrix})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	custody := func(id, material string) domain.SampleCustody {
		return domain.SampleCustody{SampleID: id, MaterialType: material, CollectionContext: "context", PackageSeal: "sealed", ReceivedCondition: "ok", HandoffEvents: []domain.HandoffEvent{{At: now, Actor: "c", Action: "collect", Condition: "ok"}, {At: now.Add(time.Minute), Actor: "c", Action: "package", Condition: "ok"}, {At: now.Add(2 * time.Minute), Actor: "c", Action: "transport", Condition: "ok"}, {At: now.Add(3 * time.Minute), Actor: "l", Action: "receive", Condition: "ok"}}}
	}
	command := func(request, actor string) Command {
		return Command{ExpectedRevision: c.Revision, RequestID: request, ActorID: actor}
	}
	c, err = service.Custodies(c.CaseID, command("custody", "custodian"), []domain.SampleCustody{custody("B", "bone"), custody("A", "wood")}, true)
	if err != nil {
		t.Fatal(err)
	}
	step := func(name string) domain.PretreatmentStep {
		return domain.PretreatmentStep{Name: name, StartedAt: now.Add(4 * time.Minute), EndedAt: now.Add(5 * time.Minute), ReagentLots: []string{"R1"}}
	}
	pretreatments := []domain.SamplePretreatmentEvidence{{SampleID: "A", Steps: []domain.PretreatmentStep{step("acid wash")}, BlankControl: "ok", MassBefore: 10, MassAfter: 8}, {SampleID: "B", Steps: []domain.PretreatmentStep{step("demineralization"), step("gelatinization")}, BlankControl: "ok", MassBefore: 10, MassAfter: 5}}
	c, err = service.SamplePretreatments(c.CaseID, command("pretreatment", "chemist"), pretreatments)
	if err != nil {
		t.Fatal(err)
	}
	batch := domain.MeasurementBatch{BatchID: "batch", InstrumentRunID: "run-1", InstrumentRunSummary: "stable", SampleReplicates: map[string][]float64{"A": {10, 13}, "B": {20, 20.1}}, ReferenceResults: []float64{49.9, 50.1}, CertifiedReferenceValue: 50, BlankResult: 3, Uncertainty: 1, Tolerance: 2}
	c, err = service.Measurement(c.CaseID, command("measurement", "analyst"), batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Deviations) != 2 {
		t.Fatalf("自动偏差数量=%d", len(c.Deviations))
	}
	for index := range c.Deviations {
		update := domain.ContaminationDeviation{DeviationID: c.Deviations[index].DeviationID, Containment: "isolate", RootCause: "cause", CorrectiveAction: "correct"}
		c, err = service.Deviation(c.CaseID, command("update-"+c.Deviations[index].DeviationID, "analyst"), update)
		if err != nil {
			t.Fatal(err)
		}
	}
	first := c.Deviations[0]
	failed := domain.RetestEvidence{InstrumentRunID: "run-2", SampleReplicates: map[string][]float64{}, ReferenceResults: []float64{50, 50.1}, CertifiedReferenceValue: 50, BlankResult: 0.1, Tolerance: 2}
	for _, id := range first.AffectedSampleIDs {
		failed.SampleReplicates[id] = []float64{10, 13}
	}
	c, err = service.Retest(c.CaseID, command("failed-retest", "analyst"), first.DeviationID, failed)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Deviations[0].RetestAttempts) != 1 || c.Deviations[0].Status != "open" {
		t.Fatal("失败复测未留痕")
	}
	for index := range c.Deviations {
		deviation := c.Deviations[index]
		values := map[string][]float64{}
		for _, id := range deviation.AffectedSampleIDs {
			values[id] = []float64{10, 10.1}
		}
		retest := domain.RetestEvidence{InstrumentRunID: "run-success-" + deviation.DeviationID, SampleReplicates: values, ReferenceResults: []float64{50, 50.1}, CertifiedReferenceValue: 50, BlankResult: 0.1, Tolerance: 2}
		c, err = service.Retest(c.CaseID, command("retest-"+deviation.DeviationID, "analyst"), deviation.DeviationID, retest)
		if err != nil {
			t.Fatal(err)
		}
	}
	reject := domain.ConclusionReview{Decision: "reject", MeasurementUncertainty: 1, Rationale: "needs work", Findings: []domain.ReviewFinding{{FindingID: "F1", EvidenceSection: "measurement", Reason: "explain", RequiredAction: "document"}, {FindingID: "F2", EvidenceSection: "custody", Reason: "explain", RequiredAction: "document"}}}
	c, err = service.Review(c.CaseID, command("reject", "reviewer"), reject)
	if err != nil {
		t.Fatal(err)
	}
	approve := domain.ConclusionReview{Decision: "approve", PublishedConclusion: "publish", MeasurementUncertainty: 1, Rationale: "resolved", ResolutionReferences: []domain.ResolutionReference{{FindingID: "F1", EvidenceDigest: "digest-1", EvidenceRevision: c.Revision}, {FindingID: "F2", EvidenceDigest: "digest-2", EvidenceRevision: c.Revision}}}
	c, err = service.Review(c.CaseID, command("approve", "reviewer"), approve)
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Archive(c.CaseID, command("archive", "reviewer"))
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := journalrepo.New(directory)
	if err != nil {
		t.Fatal(err)
	}
	report, err := recovered.Verify(c.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid {
		t.Fatalf("恢复后完整性无效: %v", report.Problems)
	}
	snapshotPath := filepath.Join(directory, c.CaseID+".json")
	snapshotBytes, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	var damaged domain.DatingCase
	if err = json.Unmarshal(snapshotBytes, &damaged); err != nil {
		t.Fatal(err)
	}
	damaged.Measurement.BlankResult = 99
	snapshotBytes, err = json.MarshalIndent(damaged, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(snapshotPath, snapshotBytes, 0644); err != nil {
		t.Fatal(err)
	}
	quarantined, err := journalrepo.New(directory)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := quarantined.Quarantined()[c.CaseID]; !ok {
		t.Fatal("损坏个案未隔离")
	}
	damagedReport, err := quarantined.Verify(c.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	if damagedReport.Valid || damagedReport.Sections["measurement"].Valid {
		t.Fatal("测量章节损坏未被定位")
	}
}
