package evidence_cache_alias_test

import (
	"chronogate/internal/application"
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"testing"
	"time"
)

func TestEvidenceCacheIsolatedAcrossReads(t *testing.T) {
	repo, err := journalrepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	current, err := service.Create(application.CreateRequest{
		CaseID: "cache-isolation-case", ExpectedRevision: 0, RequestID: "create-cache-case",
		ActorID: "operator-1", SiteContext: "墓葬 M1", DatingObjective: "木炭年代",
		SampleIDs: []string{"S1"}, Operators: []string{"operator-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	command := func(requestID, actor string) application.Command {
		return application.Command{ExpectedRevision: current.Revision, RequestID: requestID, ActorID: actor}
	}
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	current, err = service.Custody(current.CaseID, command("lock-baseline", "operator-1"), domain.SampleCustody{
		SampleID: "S1", MaterialType: "wood", CollectionContext: "M1-L2", PackageSeal: "intact", ReceivedCondition: "dry",
		HandoffEvents: []domain.HandoffEvent{
			{At: base, Actor: "operator-1", Action: "collect", Condition: "sealed"},
			{At: base.Add(time.Hour), Actor: "operator-1", Action: "receive", Condition: "intact"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	current, err = service.Pretreatment(current.CaseID, command("verify-pretreatment", "operator-1"), domain.PretreatmentEvidence{
		Steps: []string{"acid wash"}, BlankControl: "pass", ReagentLots: []string{"lot-1"}, MassBefore: 2, MassAfter: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	current, err = service.Measurement(current.CaseID, command("verify-measurement", "operator-1"), domain.MeasurementBatch{
		BatchID: "batch-1", InstrumentRunID: "run-1", SampleResults: map[string]float64{"S1": 1},
		ReferenceResults: []float64{1}, Tolerance: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	current, err = service.Approve(current.CaseID, command("approve-case", "reviewer-1"))
	if err != nil {
		t.Fatal(err)
	}
	current, err = service.Archive(current.CaseID, command("archive-case", "reviewer-1"))
	if err != nil {
		t.Fatal(err)
	}

	first, err := service.Evidence(current.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	firstReport, ok := first["integrity"].(journalrepo.IntegrityReport)
	if !ok {
		t.Fatalf("unexpected integrity type %T", first["integrity"])
	}
	firstReport.Sections["caller-only-mutation"] = journalrepo.SectionDiagnostic{ExpectedDigest: "changed", ActualDigest: "changed", Valid: false}

	second, err := service.Evidence(current.CaseID)
	if err != nil {
		t.Fatal(err)
	}
	secondReport, ok := second["integrity"].(journalrepo.IntegrityReport)
	if !ok {
		t.Fatalf("unexpected integrity type %T", second["integrity"])
	}
	if _, polluted := secondReport.Sections["caller-only-mutation"]; polluted {
		t.Fatalf("cached evidence retained a caller-owned mutation")
	}
}
