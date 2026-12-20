package domain

import (
	"fmt"
	"time"
)

type Rules struct {
	Weights                             map[string]int32
	Recent, Window                      time.Duration
	Open, Close, Medium, High, Critical int32
}
type Reason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Weight  int32  `json:"weight"`
}
type Situation struct {
	ID, Trip, External, Visit, Desk, Recipient, Code, Name, Status, Level, Prediction, Model, Zone, CloseReason, Operation, Kind string
	Seq, Score                                                                                                                   int32
	Reasons                                                                                                                      []Reason
	Probability                                                                                                                  *float64
	Arrival, Received, Opened, Updated                                                                                           time.Time
	Closed, Changed                                                                                                              *time.Time
	Operations                                                                                                                   []string
	VisitStatus, TripStatus, Availability, Failure                                                                               string
	Above, Stale                                                                                                                 bool
	Threshold                                                                                                                    float64
}

func (v *Situation) Close(reason string, at time.Time) {
	v.Status = "closed"
	v.Closed = &at
	v.CloseReason = reason
}

func (v *Situation) Evaluate(r Rules, now time.Time) {
	v.Score = 0
	v.Reasons = []Reason{}
	v.Updated = now
	add := func(k, text string) {
		w := r.Weights[k]
		v.Score += w
		v.Reasons = append(v.Reasons, Reason{k, text, w})
	}
	if v.Availability == "available" && v.Above && v.Probability != nil {
		add("high_delay_risk", fmt.Sprintf("Вероятность задержки %.0f%% не ниже порога %.0f%% (модель %s)", *v.Probability*100, v.Threshold*100, v.Model))
	}
	if v.Availability == "unavailable" {
		add("prediction_unavailable", "Прогноз недоступен: "+v.Failure)
	}
	if v.Stale {
		add("stale_data", "Нет обновлений с "+v.Received.Format(time.RFC3339))
	}
	if v.Operation == "unknown" {
		add("operation_unknown_outcome", "Исход запроса в ТМС неизвестен — требуется сверка")
	}
	if v.Operation == "rejected" || v.Operation == "failed" {
		add("operation_rejected", "ТМС отказала в запросе")
	}
	if v.Changed != nil && now.Sub(*v.Changed) <= r.Recent {
		add("plan_changed", "План изменён "+v.Changed.Format(time.RFC3339))
	}
	if d := v.Arrival.Sub(now); v.VisitStatus == "pending" && d >= 0 && d <= r.Window {
		add("reception_window_soon", fmt.Sprintf("Плановое прибытие через %d мин", int(d.Minutes())))
	}
	if v.Kind == "reception_reschedule" && (v.Operation == "accepted" || v.Operation == "pending") {
		add("slot_not_confirmed", "Перенос запрошен, слот не подтверждён")
	}
	switch {
	case v.Score >= r.Critical:
		v.Level = "critical"
	case v.Score >= r.High:
		v.Level = "high"
	case v.Score >= r.Medium:
		v.Level = "medium"
	default:
		v.Level = "low"
	}
	if v.Status == "closed" || len(v.Operations) > 0 {
		return
	}
	terminal := v.VisitStatus != "pending" && v.VisitStatus != "arrived" || v.TripStatus == "cancelled" || v.TripStatus == "completed"
	if v.Status == "" {
		if !terminal && v.Score >= r.Open {
			v.Status = "open"
			v.Opened = now
		}
		return
	}
	switch {
	case v.TripStatus == "cancelled":
		v.Close("trip_cancelled", now)
	case v.VisitStatus == "cancelled":
		v.Close("visit_cancelled", now)
	case terminal:
		v.Close("visit_completed", now)
	case v.Status == "open" && v.Score < r.Close && v.Operation == "":
		v.Close("risk_resolved", now)
	}
}
