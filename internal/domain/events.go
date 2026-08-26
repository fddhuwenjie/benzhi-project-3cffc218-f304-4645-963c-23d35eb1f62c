package domain

import (
	"fmt"
	"time"
)

func NewEvent(c *DatingCase, typ, actor, req string, payload any, prev string) AuditEvent {
	e := AuditEvent{EventID: fmt.Sprintf("%s-%d", c.CaseID, c.Revision), CaseID: c.CaseID, Revision: c.Revision, EventType: typ, ActorID: actor, RequestID: req, OccurredAt: time.Now().UTC(), PayloadDigest: Digest(payload), PreviousDigest: prev}
	e.EventDigest = eventDigest(e)
	return e
}
func eventDigest(e AuditEvent) string { e.EventDigest = ""; return Digest(e) }
func VerifyChain(events []AuditEvent) bool {
	prev := ""
	rev := 0
	for _, e := range events {
		if e.Revision != rev+1 || e.PreviousDigest != prev || eventDigest(e) != e.EventDigest {
			return false
		}
		prev = e.EventDigest
		rev = e.Revision
	}
	return true
}
