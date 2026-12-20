package domain

import (
	"bytes"
	"testing"
	"time"
)

func TestPlan(t *testing.T) {
	p := Plan{Start: Instant{Raw: "2026-01-01T10:00:00+03:00"}, Visits: []Visit{{External: "b", Seq: 2, Arrival: Instant{Raw: "2026-01-01T10:00:00Z"}}, {External: "a", Seq: 1, Arrival: Instant{Raw: "2026-01-01T09:00:00Z"}}}}
	if code := p.Normalize(); code != "" || p.Visits[0].External != "a" {
		t.Fatal(code)
	}
	hash, e := p.Hash()
	if e != nil {
		t.Fatal(e)
	}
	p.Start.Raw = "2026-01-01T07:00:00Z"
	p.Revision = 3
	p.Event = "next"
	p.Normalize()
	other, e := p.Hash()
	if e != nil || !bytes.Equal(hash, other) {
		t.Fatal(e)
	}
	p.Visits[1].Seq = 1
	if p.Normalize() != "duplicate_visit_sequence" {
		t.Fatal("дубль")
	}
	p.Visits[1].Seq = 3
	if p.Normalize() != "sequence_gap" {
		t.Fatal("разрыв")
	}
	p.Start.Raw = "2026-01-01T07:00:00"
	if p.Normalize() != "invalid_time_format" {
		t.Fatal("нет смещения")
	}
}

func TestTransitions(t *testing.T) {
	for _, v := range [][3]string{{"pending", "arrived", "arrived"}, {"pending", "unloading_started", "arrived"}, {"arrived", "skipped", "arrived"}, {"arrived", "departed", "completed"}, {"pending", "departed", "completed"}, {"pending", "skipped", "skipped"}, {"arrived", "cancelled", "cancelled"}, {"pending", "cancelled", "cancelled"}, {"completed", "arrived", "completed"}, {"skipped", "departed", "skipped"}, {"cancelled", "arrived", "cancelled"}} {
		if Next(v[0], v[1]) != v[2] {
			t.Fatal(v)
		}
	}
}

func TestPlanDigest(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	base := Visit{ID: "v1", External: "a", Seq: 1, Status: "pending", Recipient: Recipient{ID: "r1", Code: "R1"}, Arrival: Instant{UTC: at, Raw: "2026-01-01T12:00:00+03:00"}, Slot: &Slot{External: "S1", Window: Window{Start: at, End: at.Add(time.Hour)}, Confirmed: at}}
	digest := func(v Visit) []byte {
		b, e := v.PlanDigest()
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	same := base
	same.Status = "arrived"
	same.Slot = &Slot{External: "S1", Window: Window{Start: at.In(time.FixedZone("MSK", 3*3600)), End: at.Add(time.Hour)}, Confirmed: at.Add(time.Hour)}
	same.Facts = []Fact{{ID: "f1", Type: "arrived"}}
	if !bytes.Equal(digest(base), digest(same)) {
		t.Fatal("статус, факты, время подтверждения слота и зона time.Time не меняют план")
	}
	moved := base
	moved.Arrival.UTC = at.Add(time.Minute)
	if bytes.Equal(digest(base), digest(moved)) {
		t.Fatal("смена планового прибытия — изменение плана")
	}
}
