package journalappenderrotation

import (
	"chronogate/internal/application"
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJournalRotationReopensAppender(t *testing.T) {
	dir := t.TempDir()
	repo, err := journalrepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	_, err = service.Create(application.CreateRequest{
		CaseID:          "rotation-case",
		RequestID:       "create-rotation-case",
		ActorID:         "operator-a",
		SiteContext:     "遗址地层 A",
		DatingObjective: "木炭样本年代",
		SampleIDs:       []string{"sample-a"},
		Operators:       []string{"operator-a"},
	})
	if err != nil {
		t.Fatal(err)
	}

	journalPath := filepath.Join(dir, "rotation-case.jsonl")
	original, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	rotatedPath := filepath.Join(dir, "rotation-case.jsonl.previous")
	if err := os.Rename(journalPath, rotatedPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journalPath, original, 0644); err != nil {
		t.Fatal(err)
	}

	started := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	_, err = service.Custody("rotation-case", application.Command{
		ExpectedRevision: 1,
		RequestID:        "custody-after-rotation",
		ActorID:          "operator-a",
	}, domain.SampleCustody{
		SampleID:          "sample-a",
		MaterialType:      "wood",
		CollectionContext: "遗址地层 A",
		PackageSeal:       "intact",
		ReceivedCondition: "intact",
		HandoffEvents: []domain.HandoffEvent{
			{At: started, Actor: "operator-a", Action: "collect", Condition: "intact"},
			{At: started.Add(time.Hour), Actor: "operator-b", Action: "receive", Condition: "intact"},
		},
	})
	if err != nil {
		t.Fatalf("轮转后的提交失败: %v", err)
	}

	restarted, err := journalrepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := restarted.Get("rotation-case")
	if err != nil {
		t.Fatalf("重启后读取失败: %v", err)
	}
	if got.Revision != 2 || got.State != domain.BaselineLocked {
		t.Fatalf("重启后状态错误: revision=%d state=%s", got.Revision, got.State)
	}
}
