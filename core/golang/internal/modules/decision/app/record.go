package app

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
	trip "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip/facade"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/logger"
)

type Result struct {
	Decision  domain.Decision
	Operation *domain.Operation
	Replay    bool
}

func invalid(code string) error {
	return apperr.New(apperr.KindInvalid, code, "Проверьте параметры решения")
}

func check(c domain.Command, now time.Time) error {
	hasPlan := len(c.Params.Changes) > 0
	hasWindow := c.Params.Start != nil
	if (c.Kind == "plan_change") != hasPlan || (c.Kind == "reception_reschedule") != hasWindow {
		return invalid("decision_parameters_mismatch")
	}
	if (c.Recommendation == "") != (c.Outcome == "none") || c.Recommendation == "" && len(c.Citations) > 0 {
		return invalid("validation_failed")
	}
	if hasWindow && (c.Params.End == nil || !c.Params.Start.After(now) || !c.Params.End.After(*c.Params.Start)) {
		return invalid("reschedule_window_invalid")
	}
	return nil
}

func payload(d domain.Decision, t trip.Trip, id string) ([]byte, error) {
	if d.Plan != t.Version {
		return nil, apperr.New(apperr.KindConflict, "plan_version_conflict", "План рейса изменился").With(map[string]any{"current_plan_version": t.Version})
	}
	visits := map[string]trip.Visit{}
	for _, v := range t.Visits {
		visits[v.ID] = v
	}
	v := visits[d.Visit]
	if (v.Status != "pending" && v.Status != "arrived") || t.Status == "cancelled" || t.Status == "completed" {
		return nil, apperr.New(apperr.KindPrecondition, "visit_not_actionable", "Посещение завершено или отменено")
	}
	body := map[string]any{"request_id": id, "external_trip_id": t.External}
	switch d.Kind {
	case "plan_change":
		body["base_revision"] = t.Revision
		var changes []map[string]any
		for _, change := range d.Params.Changes {
			x, ok := visits[change.Visit]
			if !ok || int(change.Sequence) > len(t.Visits) {
				return nil, invalid("plan_change_invalid")
			}
			delete(visits, change.Visit)
			item := map[string]any{"external_visit_id": x.External}
			switch {
			case change.Arrival != nil:
				item["new_planned_arrival"] = change.Arrival
			case change.Sequence > 0:
				item["new_sequence"] = change.Sequence
			case change.Cancel:
				item["cancel"] = true
			default:
				return nil, invalid("plan_change_invalid")
			}
			changes = append(changes, item)
		}
		body["changes"] = changes
	case "reception_reschedule":
		if v.Point == "" {
			return nil, apperr.New(apperr.KindPrecondition, "reschedule_insufficient_data", "Не задан код точки приёмки").With(map[string]any{"missing_fields": []string{"recipient.reception_point_code"}})
		}
		body["external_visit_id"] = v.External
		body["recipient_code"] = v.Code
		body["reception_point_code"] = v.Point
		body["proposed_window"] = map[string]any{"start": d.Params.Start, "end": d.Params.End}
		body["reason_code"] = d.Params.Reason
		body["comment"] = d.Params.Comment
	}
	return json.Marshal(body)
}

func (s Service) Record(ctx context.Context, key string, c domain.Command) (Result, error) {
	p, _ := authctx.From(ctx)
	now := s.Clock.Now()
	if c.Outcome == "" || c.Outcome == "unspecified" {
		c.Outcome = "none"
	}
	if c.Citations == nil {
		c.Citations = []string{}
	}
	hash, e := c.Hash()
	if e != nil {
		return Result{}, e
	}
	var result Result
	e = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		result = Result{}
		prior, err := s.DB.Replay(ctx, p.ID.String(), key)
		if err != nil {
			return err
		}
		if prior != nil {
			if _, err = s.Situations.Situation(ctx, prior.Situation); err != nil {
				return err
			}
			if !bytes.Equal(prior.Hash, hash) {
				return apperr.New(apperr.KindConflict, "idempotency_key_reused", "Этот ключ уже использован").With(map[string]any{"decision_id": prior.ID})
			}
			result = Result{Decision: *prior, Replay: true}
			return nil
		}
		if err = check(c, now); err != nil {
			return err
		}
		v, err := s.Situations.Situation(ctx, c.Situation)
		if err != nil {
			return err
		}
		if v.Status == "closed" {
			return apperr.New(apperr.KindPrecondition, "situation_closed", "Ситуация закрыта")
		}
		if c.Recommendation != "" {
			if s.Advisory == nil {
				return apperr.New(apperr.KindUnavailable, "dependency_unavailable", "Рекомендации недоступны")
			}
			situation, ids, err := s.Advisory.Basis(ctx, c.Recommendation)
			if err != nil {
				return err
			}
			if situation != c.Situation {
				return invalid("recommendation_situation_mismatch")
			}
			for _, id := range c.Citations {
				if !slices.Contains(ids, id) {
					return invalid("validation_failed")
				}
			}
		}
		t, err := s.Trips.ForDecision(ctx, v.Trip)
		if err != nil {
			return err
		}
		d := domain.Decision{Command: c, ID: s.IDs.New().String(), Trip: v.Trip, Visit: v.Visit, Desk: v.Desk, Actor: p.ID.String(), Key: key, Hash: hash, At: now}
		request := s.IDs.New().String()
		body, err := payload(d, t, request)
		if err != nil {
			return err
		}
		if c.Kind != "no_action" {
			d.Operation = s.IDs.New().String()
			result.Operation = &domain.Operation{ID: d.Operation, Decision: d.ID, Situation: v.ID, Trip: v.Trip, Visit: v.Visit, Desk: v.Desk, Kind: d.Kind, State: "prepared", Request: request, Key: s.IDs.New().String(), Payload: body, Revision: t.Revision, Created: now, Updated: now, Next: &now}
		}
		result.Decision = d
		return s.DB.Insert(ctx, d, result.Operation)
	})
	if e != nil {
		return Result{}, e
	}
	if result.Decision.Operation != "" {
		if !result.Replay {
			if err := s.Dispatch(ctx, result.Decision.Operation, true); err != nil {
				logger.From(ctx).WarnContext(ctx, "Решение сохранено, отправка не завершена", "operation_id", result.Decision.Operation)
			}
		}
		op, err := s.Operation(ctx, result.Decision.Operation)
		if err != nil {
			return Result{}, err
		}
		result.Operation = &op
	}
	return result, nil
}
