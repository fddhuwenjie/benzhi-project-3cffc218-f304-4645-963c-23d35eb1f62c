package domain

import (
	"fmt"
	"sort"
)

type AuditChainReport struct {
	Valid                bool           `json:"valid"`
	CaseID               string         `json:"case_id"`
	EventCount           int            `json:"event_count"`
	FirstRevision        int            `json:"first_revision"`
	LastRevision         int            `json:"last_revision"`
	HeadDigest           string         `json:"head_digest"`
	EventTypes           map[string]int `json:"event_types"`
	Actors               []string       `json:"actors"`
	Problems             []string       `json:"problems"`
	FirstInvalidRevision int            `json:"first_invalid_revision,omitempty"`
}

func InspectAuditChain(caseID string, events []AuditEvent) AuditChainReport {
	report := AuditChainReport{CaseID: caseID, EventCount: len(events), EventTypes: map[string]int{}}
	if len(events) == 0 {
		report.Problems = append(report.Problems, "事件链为空")
		return report
	}
	report.FirstRevision = events[0].Revision
	report.LastRevision = events[len(events)-1].Revision
	report.HeadDigest = events[len(events)-1].EventDigest
	actors := map[string]bool{}
	requests := map[string]bool{}
	previousDigest := ""
	for index, event := range events {
		report.EventTypes[event.EventType]++
		actors[event.ActorID] = true
		if event.CaseID != caseID {
			report.Problems = append(report.Problems, fmt.Sprintf("事件 %d case_id 不匹配", index))
			if report.FirstInvalidRevision == 0 {
				report.FirstInvalidRevision = index + 1
			}
		}
		if event.Revision != index+1 {
			report.Problems = append(report.Problems, fmt.Sprintf("事件 %d revision 不连续", index))
			if report.FirstInvalidRevision == 0 {
				report.FirstInvalidRevision = index + 1
			}
		}
		if event.PreviousDigest != previousDigest {
			report.Problems = append(report.Problems, fmt.Sprintf("事件 %d previous_digest 不匹配", index))
			if report.FirstInvalidRevision == 0 {
				report.FirstInvalidRevision = index + 1
			}
		}
		if eventDigest(event) != event.EventDigest {
			report.Problems = append(report.Problems, fmt.Sprintf("事件 %d event_digest 不匹配", index))
			if report.FirstInvalidRevision == 0 {
				report.FirstInvalidRevision = index + 1
			}
		}
		if requests[event.RequestID] {
			report.Problems = append(report.Problems, fmt.Sprintf("request_id %s 重复", event.RequestID))
		}
		requests[event.RequestID] = true
		previousDigest = event.EventDigest
	}
	for actor := range actors {
		report.Actors = append(report.Actors, actor)
	}
	sort.Strings(report.Actors)
	sort.Strings(report.Problems)
	report.Valid = len(report.Problems) == 0
	return report
}

func AuditEventSummary(events []AuditEvent) []string {
	out := make([]string, 0, len(events))
	for _, event := range events {
		out = append(out, fmt.Sprintf("%d:%s:%s", event.Revision, event.EventType, event.EventDigest))
	}
	return out
}
