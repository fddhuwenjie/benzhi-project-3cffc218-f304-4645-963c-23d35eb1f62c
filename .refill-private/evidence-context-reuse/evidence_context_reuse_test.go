package evidence_context_reuse_test

import (
	"chronogate/internal/application"
	"chronogate/internal/httpapi"
	"chronogate/internal/journalrepo"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEvidenceContextIsRequestScoped(t *testing.T) {
	repo, err := journalrepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	_, err = service.Create(application.CreateRequest{
		CaseID:          "context-case",
		RequestID:       "create-context-case",
		ActorID:         "operator",
		SiteContext:     "context-site",
		DatingObjective: "context-objective",
		SampleIDs:       []string{"sample-1"},
		Operators:       []string{"operator"},
	})
	if err != nil {
		t.Fatal(err)
	}

	handler := httpapi.New(service).Handler()
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	first := httptest.NewRequest(http.MethodGet, "/v1/cases/context-case/integrity", nil).WithContext(firstCtx)
	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, first)
	if !strings.Contains(firstResponse.Body.String(), "个案尚未归档") {
		t.Fatalf("首次查询未进入预期领域校验: %s", firstResponse.Body.String())
	}
	cancelFirst()

	second := httptest.NewRequest(http.MethodGet, "/v1/cases/context-case/integrity", nil)
	secondResponse := httptest.NewRecorder()
	handler.ServeHTTP(secondResponse, second)
	if !strings.Contains(secondResponse.Body.String(), "个案尚未归档") {
		t.Fatalf("后续健康请求复用了已取消的 context: %s", secondResponse.Body.String())
	}
}
