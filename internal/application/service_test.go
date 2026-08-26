package application

import (
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"testing"
	"time"
)

func TestFullLifecycle(t *testing.T) {
	r, e := journalrepo.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	s := New(r)
	c, e := s.Create(CreateRequest{CaseID: "c1", RequestID: "create-1", ActorID: "op", SiteContext: "site", DatingObjective: "obj", SampleIDs: []string{"S1"}, Operators: []string{"op"}})
	if e != nil {
		t.Fatal(e)
	}
	ts := time.Now()
	cmd := func(n int, a string) Command {
		return Command{ExpectedRevision: n, RequestID: a + string(rune(n)), ActorID: a}
	}
	c, e = s.Custody("c1", cmd(1, "op"), domain.SampleCustody{SampleID: "S1", MaterialType: "wood", CollectionContext: "unit-1", PackageSeal: "ok", ReceivedCondition: "ok", HandoffEvents: []domain.HandoffEvent{{At: ts, Actor: "a", Action: "collect", Condition: "ok"}, {At: ts.Add(time.Hour), Actor: "b", Action: "receive", Condition: "ok"}}})
	if e != nil {
		t.Fatal(e)
	}
	c, e = s.Pretreatment("c1", cmd(c.Revision, "op"), domain.PretreatmentEvidence{Steps: []string{"acid wash"}, BlankControl: "ok", ReagentLots: []string{"r"}, MassBefore: 2, MassAfter: 1})
	if e != nil {
		t.Fatal(e)
	}
	c, e = s.Measurement("c1", cmd(c.Revision, "op"), domain.MeasurementBatch{BatchID: "b", InstrumentRunID: "i", SampleResults: map[string]float64{"S1": 1}, ReferenceResults: []float64{1}, Tolerance: 2})
	if e != nil {
		t.Fatal(e)
	}
	c, e = s.Approve("c1", cmd(c.Revision, "review"))
	if e != nil {
		t.Fatal(e)
	}
	c, e = s.Archive("c1", cmd(c.Revision, "review"))
	if e != nil || c.State != domain.Archived {
		t.Fatalf("archive: %v", e)
	}
}
