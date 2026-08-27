package manifestidempotencyghost

import (
	"chronogate/internal/application"
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestArchiveManifestFailureIsNotReplayable(t *testing.T) {
	dir := t.TempDir()
	repo, err := journalrepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	c, err := service.Create(application.CreateRequest{
		CaseID: "manifest-case", RequestID: "create", ActorID: "operator",
		SiteContext: "site", DatingObjective: "年代", SampleIDs: []string{"S1"}, Operators: []string{"operator"},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	custody := domain.SampleCustody{
		SampleID: "S1", MaterialType: "wood", CollectionContext: "unit", PackageSeal: "sealed", ReceivedCondition: "ok",
		HandoffEvents: []domain.HandoffEvent{{At: now, Actor: "collector", Action: "collect", Condition: "ok"}, {At: now.Add(time.Minute), Actor: "receiver", Action: "receive", Condition: "ok"}},
	}
	c, err = service.Custody("manifest-case", application.Command{ExpectedRevision: c.Revision, RequestID: "custody", ActorID: "operator"}, custody)
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Pretreatment("manifest-case", application.Command{ExpectedRevision: c.Revision, RequestID: "pretreatment", ActorID: "operator"}, domain.PretreatmentEvidence{
		Steps: []string{"acid wash"}, BlankControl: "ok", ReagentLots: []string{"lot-1"}, MassBefore: 2, MassAfter: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Measurement("manifest-case", application.Command{ExpectedRevision: c.Revision, RequestID: "measurement", ActorID: "operator"}, domain.MeasurementBatch{
		BatchID: "batch", InstrumentRunID: "run-1", SampleResults: map[string]float64{"S1": 1}, ReferenceResults: []float64{1}, Tolerance: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err = service.Approve("manifest-case", application.Command{ExpectedRevision: c.Revision, RequestID: "approve", ActorID: "reviewer"})
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "manifest-case.manifest.json")
	if err := os.Mkdir(manifestPath, 0755); err != nil {
		t.Fatal(err)
	}
	archiveCmd := application.Command{ExpectedRevision: c.Revision, RequestID: "archive-once", ActorID: "reviewer"}
	if _, err := service.Archive("manifest-case", archiveCmd); err == nil {
		t.Fatal("expected manifest write failure")
	}
	// The failed call must not become a successful idempotent replay.
	if replay, err := service.Archive("manifest-case", archiveCmd); err == nil {
		t.Fatalf("failed archive was replayed as success: state=%s revision=%d", replay.State, replay.Revision)
	}
}

