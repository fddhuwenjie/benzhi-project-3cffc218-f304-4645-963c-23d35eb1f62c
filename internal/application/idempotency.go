package application

import (
	"bytes"
	"chronogate/internal/domain"
	"encoding/json"
	"errors"
)

type normalizedCommand struct {
	CaseID           string `json:"case_id"`
	ExpectedRevision int    `json:"expected_revision"`
	ActorID          string `json:"actor_id"`
	EventType        string `json:"event_type"`
	Data             any    `json:"data"`
}

func normalizedCommandDigest(caseID, eventType string, cmd Command) (string, error) {
	var data any
	if len(bytes.TrimSpace(cmd.Data)) > 0 && string(bytes.TrimSpace(cmd.Data)) != "null" {
		decoder := json.NewDecoder(bytes.NewReader(cmd.Data))
		decoder.UseNumber()
		if err := decoder.Decode(&data); err != nil {
			return "", errors.New("data 不是有效 JSON")
		}
		if decoder.More() {
			return "", errors.New("data 包含多余 JSON 内容")
		}
	}
	value := normalizedCommand{CaseID: caseID, ExpectedRevision: cmd.ExpectedRevision, ActorID: cmd.ActorID, EventType: eventType, Data: data}
	return domain.Digest(value), nil
}

func normalizeCreateDigest(request CreateRequest) string {
	copyRequest := request
	copyRequest.SampleIDs = append([]string(nil), request.SampleIDs...)
	copyRequest.Operators = append([]string(nil), request.Operators...)
	return domain.Digest(copyRequest)
}
