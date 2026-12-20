package domain

import (
	"math"
	"testing"
	"time"
)

func TestAccept(t *testing.T) {
	for _, c := range []struct {
		p               float64
		version, status string
		stale           bool
	}{{.53, "v2", "current", false}, {1.2, "v2", "rejected_invalid", false}, {math.NaN(), "v2", "rejected_invalid", false}, {.5, "v1", "rejected_invalid", false}, {.5, "v2", "rejected_stale", true}} {
		r := Result{Probability: c.p, Model: c.version}
		status, _ := r.Validate([]string{"v2"}, true, c.stale)
		if status != c.status {
			t.Fatal(c)
		}
	}
}

func TestApplicable(t *testing.T) {
	at := time.Unix(100, 0)
	if Reason("planned", "pending", &at, at, at) != "planned_time_passed" || Reason("planned", "pending", nil, at, at) != "no_telemetry" {
		t.Fatal("применимость")
	}
}
