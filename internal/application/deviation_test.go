package application

import (
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"testing"
	"time"
)

func TestDeviationRetestAndReviewRejection(t *testing.T) {
	repo, err := journalrepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := New(repo)
	c, err := service.Create(CreateRequest{CaseID: "deviation-case", RequestID: "create", ActorID: "operator", SiteContext: "遗址", DatingObjective: "目标", SampleIDs: []string{"S1"}, Operators: []string{"operator"}})
	if err != nil {
		t.Fatal(err)
	}
	command := func(revision int, request, actor string) Command {
		return Command{ExpectedRevision: revision, RequestID: request, ActorID: actor}
	}
	now := time.Now().UTC()
	custody := domain.SampleCustody{SampleID: "S1", MaterialType: "wood", CollectionContext: "context", PackageSeal: "seal", ReceivedCondition: "ok", HandoffEvents: []domain.HandoffEvent{{At: now, Actor: "a", Action: "collect", Condition: "ok"}, {At: now.Add(time.Minute), Actor: "b", Action: "receive", Condition: "ok"}}}
	c, err = service.Custody(c.CaseID, command(c.Revision, "custody", "operator"), custody)
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Pretreatment(c.CaseID, command(c.Revision, "pretreatment", "operator"), domain.PretreatmentEvidence{Steps: []string{"acid wash"}, BlankControl: "ok", ReagentLots: []string{"R"}, MassBefore: 10, MassAfter: 8})
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Measurement(c.CaseID, command(c.Revision, "measurement", "operator"), domain.MeasurementBatch{BatchID: "B", InstrumentRunID: "I", SampleResults: map[string]float64{"S1": 10}, ReferenceResults: []float64{10, 10.1}, BlankResult: 3, Repeatability: 0.1, Uncertainty: 1, Tolerance: 2})
	if err != nil {
		t.Fatal(err)
	}
	if c.Measurement.GateDecision != "fail" {
		t.Fatal("期望失败门禁被保存")
	}
	deviation := domain.ContaminationDeviation{DeviationID: "D1", TriggerType: "blank_anomaly", AffectedSampleIDs: []string{"S1"}, Severity: "high", Containment: "隔离", RootCause: "试剂", CorrectiveAction: "更换试剂"}
	c, err = service.Deviation(c.CaseID, command(c.Revision, "deviation", "operator"), deviation)
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Retest(c.CaseID, command(c.Revision, "retest", "operator"), "D1", domain.RetestEvidence{Values: []float64{10, 10.2}, BlankResult: 0.1, Tolerance: 2})
	if err != nil {
		t.Fatal(err)
	}
	reject := domain.ConclusionReview{Decision: "reject", MeasurementUncertainty: 1, Rationale: "需要补充解释"}
	c, err = service.Review(c.CaseID, command(c.Revision, "reject", "reviewer"), reject)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != domain.DeviationResolved {
		t.Fatalf("驳回后状态错误: %s", c.State)
	}
	approve := domain.ConclusionReview{Decision: "approve", PublishedConclusion: "可发布", MeasurementUncertainty: 1, Rationale: "补充解释已复核"}
	c, err = service.Review(c.CaseID, command(c.Revision, "approve", "reviewer"), approve)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != domain.Approved {
		t.Fatalf("签发状态错误: %s", c.State)
	}
}
