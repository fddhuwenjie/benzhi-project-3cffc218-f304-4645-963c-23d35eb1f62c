package partialcommit_test

import (
	"chronogate/internal/application"
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFailedSnapshotCommitLeavesJournalUnchanged(t *testing.T) {
	dataDir := t.TempDir()
	repo, err := journalrepo.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	_, err = service.Create(application.CreateRequest{
		CaseID:          "atomic-case",
		RequestID:       "create",
		ActorID:         "operator",
		SiteContext:     "site",
		DatingObjective: "objective",
		SampleIDs:       []string{"S1"},
		Operators:       []string{"operator"},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(dataDir, "atomic-case.json")
	originalSnapshot, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(snapshotPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(snapshotPath, 0755); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0).UTC()
	_, commitErr := service.Custody("atomic-case", application.Command{ExpectedRevision: 1, RequestID: "custody", ActorID: "operator"}, domain.SampleCustody{
		SampleID:          "S1",
		MaterialType:      "wood",
		CollectionContext: "context",
		PackageSeal:       "sealed",
		ReceivedCondition: "intact",
		HandoffEvents: []domain.HandoffEvent{
			{At: now, Actor: "collector", Action: "collect", Condition: "intact"},
			{At: now.Add(time.Hour), Actor: "receiver", Action: "receive", Condition: "intact"},
		},
	})
	if commitErr == nil {
		t.Fatal("fault injection did not fail the snapshot commit")
	}
	if err := os.Remove(snapshotPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapshotPath, originalSnapshot, 0644); err != nil {
		t.Fatal(err)
	}
	recovered, err := journalrepo.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if reason, quarantined := recovered.Quarantined()["atomic-case"]; quarantined || len(recovered.Events("atomic-case")) != 1 {
		t.Fatalf("TestFailedSnapshotCommitLeavesJournalUnchanged: rejected command polluted durable journal, quarantine=%q events=%d", reason, len(recovered.Events("atomic-case")))
	}
}
