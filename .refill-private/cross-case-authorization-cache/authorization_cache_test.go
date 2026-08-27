package authorizationcache_test

import (
	"chronogate/internal/application"
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"encoding/json"
	"testing"
	"time"
)

func TestAuthorizationCacheIsScopedToCase(t *testing.T) {
	repo, err := journalrepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)

	create := func(caseID string, matrix *domain.ResponsibilityMatrix) *domain.DatingCase {
		created, createErr := service.Create(application.CreateRequest{
			CaseID: caseID, ExpectedRevision: 0, RequestID: "create-" + caseID,
			ActorID: "shared-operator", SiteContext: "遗址地层", DatingObjective: "年代范围",
			SampleIDs: []string{"sample-1"}, Operators: []string{"shared-operator", "case-owner"},
			ResponsibilityMatrix: matrix,
		})
		if createErr != nil {
			t.Fatalf("创建 %s: %v", caseID, createErr)
		}
		return created
	}
	allowed := create("case-alpha", &domain.ResponsibilityMatrix{
		SamplingHandoff: []string{"shared-operator"}, Pretreatment: []string{"shared-operator"}, Measurement: []string{"shared-operator"},
	})
	restricted := create("case-beta", &domain.ResponsibilityMatrix{
		SamplingHandoff: []string{"case-owner"}, Pretreatment: []string{"case-owner"}, Measurement: []string{"case-owner"},
	})

	custody := func() domain.SampleCustody {
		start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		return domain.SampleCustody{
			SampleID: "sample-1", MaterialType: "wood", CollectionContext: "原始层位",
			PackageSeal: "sealed", ReceivedCondition: "intact",
			HandoffEvents: []domain.HandoffEvent{
				{At: start, Actor: "shared-operator", Action: "collect", Condition: "intact"},
				{At: start.Add(time.Minute), Actor: "case-owner", Action: "package", Condition: "sealed"},
				{At: start.Add(2 * time.Minute), Actor: "case-owner", Action: "transport", Condition: "sealed"},
				{At: start.Add(3 * time.Minute), Actor: "case-owner", Action: "receive", Condition: "intact"},
			},
		}
	}
	command := func(revision int, requestID string) application.Command {
		data, marshalErr := json.Marshal(custody())
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		return application.Command{ExpectedRevision: revision, RequestID: requestID, ActorID: "shared-operator", Data: data}
	}

	if _, err = service.Custody(allowed.CaseID, command(allowed.Revision, "custody-alpha"), custody()); err != nil {
		t.Fatalf("预热合法授权: %v", err)
	}
	_, unauthorizedErr := service.Custody(restricted.CaseID, command(restricted.Revision, "custody-beta"), custody())
	current, getErr := service.Get(restricted.CaseID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if unauthorizedErr == nil || current.Revision != restricted.Revision || current.State != domain.Draft {
		t.Fatalf("职责矩阵不允许的跨个案命令被授权缓存放行: err=%v revision=%d state=%s", unauthorizedErr, current.Revision, current.State)
	}
}
