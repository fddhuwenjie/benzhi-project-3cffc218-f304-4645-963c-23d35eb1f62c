package quarantineerrorchain_test

import (
	"bytes"
	"chronogate/internal/application"
	"chronogate/internal/httpapi"
	"chronogate/internal/journalrepo"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuarantineErrorChainPreserved(t *testing.T) {
	dir := t.TempDir()
	repo, err := journalrepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(repo)
	_, err = service.Create(application.CreateRequest{
		CaseID:          "case-quarantined",
		RequestID:       "create-quarantined",
		ActorID:         "operator-a",
		SiteContext:     "遗址地层 A",
		DatingObjective: "确认木炭样本年代",
		SampleIDs:       []string{"sample-a"},
		Operators:       []string{"operator-a"},
	})
	if err != nil {
		t.Fatal(err)
	}

	journalPath := filepath.Join(dir, "case-quarantined.jsonl")
	if err := os.WriteFile(journalPath, []byte("损坏的审计事件\n"), 0644); err != nil {
		t.Fatal(err)
	}
	restarted, err := journalrepo.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.Get("case-quarantined"); !errors.Is(err, journalrepo.ErrQuarantined) {
		t.Fatalf("仓储前置条件错误：期望可识别的隔离错误，得到 %v", err)
	}

	body := map[string]any{
		"expected_revision": 1,
		"request_id":        "custody-after-quarantine",
		"actor_id":          "operator-a",
		"data": map[string]any{
			"sample_id":          "sample-a",
			"material_type":      "wood",
			"collection_context": "遗址地层 A",
			"package_seal":       "intact",
			"received_condition": "intact",
			"handoff_events": []map[string]any{
				{"at": "2026-01-01T00:00:00Z", "actor": "operator-a", "action": "collect", "condition": "intact"},
				{"at": "2026-01-01T01:00:00Z", "actor": "operator-b", "action": "receive", "condition": "intact"},
			},
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/cases/case-quarantined/custody", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	httpapi.New(application.New(restarted)).Handler().ServeHTTP(recorder, req)

	var response struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("响应不是有效 JSON: %v", err)
	}
	if recorder.Code != http.StatusConflict || response.Error.Code != "case_quarantined" || !strings.Contains(response.Error.Message, "隔离") {
		t.Fatalf("隔离错误链在跨层传播后应映射为 409 case_quarantined，得到 status=%d code=%q message=%q", recorder.Code, response.Error.Code, response.Error.Message)
	}
}
