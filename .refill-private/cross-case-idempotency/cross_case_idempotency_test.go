package crosscaseidempotency

import (
	"bytes"
	"chronogate/internal/application"
	"chronogate/internal/httpapi"
	"chronogate/internal/journalrepo"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestIDScopedToCase(t *testing.T) {
	repo, err := journalrepo.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := httpapi.New(application.New(repo)).Handler()

	create := func(caseID string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"case_id":%q,"expected_revision":0,"request_id":"shared-create-request","actor_id":"custodian","site_context":"遗址地层","dating_objective":"测定年代","sample_ids":["S1"],"operators":["custodian"]}`, caseID)
		request := httptest.NewRequest(http.MethodPost, "/v1/cases", bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}

	if response := create("case-alpha"); response.Code != http.StatusCreated {
		t.Fatalf("首次建档状态码=%d，响应=%s", response.Code, response.Body.String())
	}
	if response := create("case-beta"); response.Code != http.StatusCreated {
		t.Fatalf("TestRequestIDScopedToCase: 不同 case_id 复用 request_id 应独立建档，状态码=%d，响应=%s", response.Code, response.Body.String())
	}
	if _, err := repo.Get("case-beta"); err != nil {
		t.Fatalf("第二个个案未持久化: %v", err)
	}
}
