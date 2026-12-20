package domain

import (
	"testing"
	"time"
)

func TestRules(t *testing.T) {
	now := time.Unix(100000, 0)
	p := .62
	rules := Rules{Weights: map[string]int32{"high_delay_risk": 50, "stale_data": 15, "reception_window_soon": 25, "prediction_unavailable": 20, "operation_unknown_outcome": 60, "operation_rejected": 40, "plan_changed": 10, "slot_not_confirmed": 10}, Window: time.Hour, Recent: time.Hour, Critical: 80, High: 50, Medium: 25, Open: 25, Close: 15}
	for _, tc := range []struct {
		v     Situation
		score int32
	}{
		{Situation{Probability: &p, Model: "v2", Above: true, Availability: "available"}, 50},
		{Situation{Availability: "unavailable"}, 20},
		{Situation{Stale: true}, 15},
		{Situation{Operation: "unknown"}, 60},
		{Situation{Operation: "rejected"}, 40},
		{Situation{Changed: &now}, 10},
		{Situation{VisitStatus: "pending", Arrival: now}, 25},
		{Situation{Kind: "reception_reschedule", Operation: "accepted"}, 10},
		{Situation{VisitStatus: "pending", Arrival: now, Stale: true, Operation: "unknown"}, 100},
	} {
		v := tc.v
		v.Evaluate(rules, now)
		if v.Score != tc.score {
			t.Fatal(v, tc.score)
		}
	}
	v := Situation{VisitStatus: "pending", Arrival: now}
	v.Evaluate(rules, now)
	if v.Status != "open" {
		t.Fatal(v)
	}
	v.Arrival = now.Add(4 * time.Hour)
	v.Stale = true
	v.Evaluate(rules, now)
	if v.Status != "open" {
		t.Fatal(v)
	}
	v.Stale = false
	v.Evaluate(rules, now)
	if v.Status != "closed" {
		t.Fatal(v)
	}
}
