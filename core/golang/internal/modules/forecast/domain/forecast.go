package domain

import (
	"math"
	"slices"
	"time"
)

type Result struct {
	Request, Trip, Visit, Snapshot, Model, SHA, Outcome, Failure string
	Probability                                                  float64
	Produced                                                     time.Time
}
type Prediction struct {
	Result
	ID, Status, Event, FeatureSet string
	Version                       int64
	Threshold                     float64
	Above                         bool
	Accepted                      time.Time
}
type State struct {
	Visit, Availability, Reason string
	Prediction                  *Prediction
}

func (r Result) Validate(versions []string, match, stale bool) (string, string) {
	switch {
	case !match:
		return "rejected_invalid", "identity_mismatch"
	case math.IsNaN(r.Probability) || r.Probability < 0 || r.Probability > 1:
		return "rejected_invalid", "invalid_probability"
	case !slices.Contains(versions, r.Model):
		return "rejected_invalid", "invalid_model_version"
	case stale:
		return "rejected_stale", "stale_snapshot"
	default:
		return "current", ""
	}
}

func Reason(trip, visit string, observed *time.Time, start, eta time.Time) string {
	switch {
	case trip == "cancelled":
		return "trip_cancelled"
	case visit == "cancelled":
		return "visit_cancelled"
	case trip == "completed" || visit != "pending":
		return "visit_completed"
	case observed == nil || observed.Before(start):
		return "no_telemetry"
	case !observed.Before(eta):
		return "planned_time_passed"
	default:
		return ""
	}
}
