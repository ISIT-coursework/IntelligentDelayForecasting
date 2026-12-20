package app

import (
	"context"
	"errors"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/authctx"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

func (s Service) Operation(ctx context.Context, id string) (domain.Operation, error) {
	o, e := s.DB.Operation(ctx, id, false)
	if e != nil {
		return o, e
	}
	p, _ := authctx.From(ctx)
	desk, err := xid.Parse(o.Desk)
	if err != nil || !p.CanAccessDesk(desk) {
		return domain.Operation{}, ErrOperation
	}
	return o, nil
}

func (s Service) Get(ctx context.Context, id string) (Result, error) {
	d, e := s.DB.Decision(ctx, id)
	if e != nil {
		return Result{}, e
	}
	if _, e = s.Situations.Situation(ctx, d.Situation); e != nil {
		return Result{}, ErrDecision
	}
	r := Result{Decision: d}
	if d.Operation != "" {
		op, err := s.Operation(ctx, d.Operation)
		if err != nil {
			return Result{}, err
		}
		r.Operation = &op
	}
	return r, nil
}

func (s Service) apply(ctx context.Context, o domain.Operation, u domain.Update, source string) error {
	now := s.Clock.Now()
	next := domain.Next(o.State, u.State, source)
	if next == o.State && source != "reconciliation" {
		return nil
	}
	if u.External != "" && o.External != "" && u.External != o.External {
		return invalid("external_operation_id_mismatch")
	}
	if u.External != "" {
		o.External = u.External
	}
	tr := domain.Transition{From: o.State, To: next, At: now, Reason: u.Reason, Source: source}
	o.State = next
	o.Updated = now
	o.Error = u.Reason
	o.Next = nil
	o.Deadline = nil
	o.Owner = ""
	if source == "reconciliation" {
		o.Checks++
	}
	if next == "confirmed" && u.ValidSlot() {
		o.Slot = u.Slot
		o.Start = u.Start
		o.End = u.End
	}
	switch {
	case next == "sending":
		o.Attempts++
		o.Owner = s.Owner
		deadline := now.Add(s.Lease)
		o.Deadline = &deadline
	case domain.Final(next):
		o.Completed = &now
	case next == "unknown" && int(o.Checks) >= s.MaxChecks:
	default:
		delay := s.Backoff[min(int(o.Checks), len(s.Backoff)-1)]
		if next == "accepted" || next == "pending" {
			delay = s.Pending
		}
		if next == "prepared" && source == "reconciliation" {
			delay = 0
		}
		at := now.Add(delay)
		o.Next = &at
	}
	return s.DB.Save(ctx, o, tr)
}

func (s Service) Dispatch(ctx context.Context, id string, inline bool) error {
	var send domain.Operation
	e := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		send = domain.Operation{}
		o, err := s.DB.Operation(ctx, id, true)
		if err != nil {
			return err
		}
		if o.State != "prepared" || o.Next == nil || o.Next.After(s.Clock.Now()) {
			return nil
		}
		if int(o.Attempts) >= s.MaxSubmit {
			return s.apply(ctx, o, domain.Update{State: "failed", Reason: "delivery_failed"}, "system")
		}
		send = o
		return s.apply(ctx, o, domain.Update{State: "sending"}, "system")
	})
	if e != nil || send.ID == "" {
		return e
	}
	call := ctx
	if inline {
		var cancel context.CancelFunc
		call, cancel = context.WithTimeout(ctx, s.Inline)
		defer cancel()
	}
	u := s.TMS.Call(call, send, false)
	return s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.DB.Operation(ctx, id, true)
		if err != nil {
			return err
		}
		if o.State != "sending" || o.Attempts != send.Attempts+1 {
			return nil
		}
		return s.apply(ctx, o, u, "submit_response")
	})
}

func (s Service) Reconcile(ctx context.Context, id string, manual bool) error {
	var o domain.Operation
	var e error
	if manual {
		o, e = s.Operation(ctx, id)
	} else {
		o, e = s.DB.Operation(ctx, id, false)
	}
	if e != nil {
		return e
	}
	if !domain.Reconcilable(o.State) {
		return ErrReconcile
	}
	u := s.TMS.Call(ctx, o, true)
	e = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := s.DB.Operation(ctx, id, true)
		if err != nil {
			return err
		}
		if current.State != o.State || current.Checks != o.Checks {
			return nil
		}
		return s.apply(ctx, current, u, "reconciliation")
	})
	if e == nil && u.State == "" && manual {
		return apperr.New(apperr.KindUnavailable, "dependency_unavailable", "ТМС недоступна").With(map[string]any{"dependency": "tms"})
	}
	return e
}

func (s Service) Tick(ctx context.Context, dispatch bool) error {
	ids, e := s.DB.Due(ctx, dispatch, s.Clock.Now())
	if e != nil {
		return e
	}
	for _, id := range ids {
		if dispatch {
			e = s.Dispatch(ctx, id, false)
		} else {
			var reconcile bool
			e = s.Tx.WithinTx(ctx, func(ctx context.Context) error {
				o, err := s.DB.Operation(ctx, id, true)
				if err != nil {
					return err
				}
				now := s.Clock.Now()
				if o.State == "sending" && o.Deadline != nil && o.Deadline.Before(now) {
					return s.apply(ctx, o, domain.Update{State: "unknown", Reason: "sending_lease_expired"}, "system")
				}
				reconcile = domain.Reconcilable(o.State) && o.Next != nil && !o.Next.After(now)
				return nil
			})
			if e == nil && reconcile {
				e = s.Reconcile(ctx, id, false)
			}
		}
		if e != nil && !errors.Is(e, ErrReconcile) && !errors.Is(e, ErrOperation) {
			return e
		}
	}
	return nil
}

type Callback struct{ Object, Result, Code string }

func (s Service) Callback(ctx context.Context, event, request string, u domain.Update) (Callback, error) {
	var result Callback
	e := s.Tx.WithinTx(ctx, func(ctx context.Context) error {
		id, dup, err := s.DB.Claim(ctx, event, request)
		if err != nil {
			return err
		}
		if dup {
			result = Callback{Object: id, Result: "duplicate"}
			return nil
		}
		id, err = s.DB.ByRequest(ctx, request)
		if err != nil {
			return err
		}
		if id == "" {
			result = Callback{Result: "unmatched", Code: "unknown_request"}
			return s.DB.Finish(ctx, event, "", result.Result)
		}
		o, err := s.DB.Operation(ctx, id, true)
		if err != nil {
			return err
		}
		result = Callback{Object: id, Result: "updated"}
		switch {
		case u.Reason == "invalid_time_format":
			result.Result = "invalid"
			result.Code = u.Reason
		case o.External != "" && u.External != "" && u.External != o.External:
			result.Result = "invalid"
			result.Code = "external_operation_id_mismatch"
		case o.Kind == "reception_reschedule" && u.State == "confirmed" && !u.ValidSlot():
			result.Result = "invalid"
			result.Code = "slot_required"
		case domain.Next(o.State, u.State, "tms_callback") == o.State:
			result.Result = "duplicate"
		default:
			if err = s.apply(ctx, o, u, "tms_callback"); err != nil {
				return err
			}
		}
		return s.DB.Finish(ctx, event, id, result.Result)
	})
	return result, e
}
