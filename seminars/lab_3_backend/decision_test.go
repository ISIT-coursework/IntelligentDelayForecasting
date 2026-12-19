package decision

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

type memoryRepository struct {
	version uint64
	op      Operation
}

func (m *memoryRepository) Register(_ context.Context, actorID string, req Request) (Operation, bool, error) {
	if m.op.ID != "" && m.op.Request.IdempotencyKey == req.IdempotencyKey {
		if m.op.ActorID == actorID && m.op.Request == req {
			return m.op, false, nil
		}
		return Operation{}, false, ErrConflict
	}
	if m.version != req.PlanVersion || m.op.ID != "" {
		return Operation{}, false, ErrConflict
	}
	m.op = Operation{ID: "OP-1", ActorID: actorID, Request: req, State: Created}
	return m.op, true, nil
}

func (m *memoryRepository) Load(_ context.Context, id string) (Operation, error) {
	if id == "" || m.op.ID != id {
		return Operation{}, errors.New("operation missing")
	}
	return m.op, nil
}

func (m *memoryRepository) SaveResult(ctx context.Context, id string, result ExternalResult) (Operation, error) {
	if err := ctx.Err(); err != nil {
		return Operation{}, err
	}
	op, err := m.Load(ctx, id)
	if err != nil {
		return Operation{}, err
	}
	if op.State != Executed && op.State != Rejected {
		m.op.State = result.State
		m.op.ConfirmedSlotID = result.ConfirmedSlotID
	}
	return m.op, nil
}

type simulator struct {
	repo         *memoryRepository
	submitResult ExternalResult
	lookupResult ExternalResult
	submitError  error
	cancel       context.CancelFunc
	submits      int
	lookups      int
}

func (s *simulator) Submit(_ context.Context, id string, req Request) (ExternalResult, error) {
	s.submits++
	if s.repo.op.ID != id || s.repo.op.Request != req || s.repo.op.State != Created {
		return ExternalResult{}, errors.New("request was not registered before sending")
	}
	if s.cancel != nil {
		s.cancel()
	}
	return s.submitResult, s.submitError
}

func (s *simulator) Lookup(_ context.Context, _ string) (ExternalResult, error) {
	s.lookups++
	return s.lookupResult, nil
}

func fixture(kind ActionKind) (*DecisionService, *simulator, Actor, DecisionCommand) {
	repo := &memoryRepository{version: 17}
	tms := &simulator{repo: repo, submitResult: ExternalResult{RequestID: "OP-1", State: Accepted}}
	service := NewDecisionService(repo, tms, map[ActionKind]ActionStrategy{
		ChangePlan: PlanChangeStrategy{}, ShiftAcceptance: AcceptanceShiftStrategy{},
	})
	at := time.Date(2026, 11, 20, 15, 0, 0, 0, time.FixedZone("MSK", 3*60*60))
	cmd := DecisionCommand{VisitID: "V-42", PlanVersion: 17, IdempotencyKey: "key-1", Kind: kind}
	if kind == ChangePlan {
		cmd.PlannedAt = at
	} else {
		cmd.SlotFrom, cmd.SlotTo = at, at.Add(time.Hour)
	}
	return service, tms, Actor{ID: "D-1", Role: "dispatcher"}, cmd
}

func TestConfirmStrategies(t *testing.T) {
	for _, kind := range []ActionKind{ChangePlan, ShiftAcceptance} {
		t.Run(string(kind), func(t *testing.T) {
			s, tms, actor, cmd := fixture(kind)
			got, err := s.Confirm(context.Background(), actor, cmd)
			if err != nil || tms.submits != 1 || got.State != Accepted || got.ConfirmedSlotID != "" {
				t.Fatalf("operation=%+v submits=%d error=%v", got, tms.submits, err)
			}
			req := got.Request
			if req.Kind != kind {
				t.Fatalf("wrong strategy: %s", req.Kind)
			}
			if kind == ChangePlan && (req.PlannedAt != cmd.PlannedAt.UTC() || !req.SlotFrom.IsZero() || !req.SlotTo.IsZero()) {
				t.Fatalf("invalid plan payload: %+v", req)
			}
			if kind == ShiftAcceptance && (req.SlotFrom != cmd.SlotFrom.UTC() || req.SlotTo != cmd.SlotTo.UTC() || !req.PlannedAt.IsZero()) {
				t.Fatalf("invalid slot payload: %+v", req)
			}
		})
	}
}

func TestConfirmRejectsInvalidCommand(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Actor, *DecisionCommand)
		want error
	}{
		{"analyst", func(a *Actor, _ *DecisionCommand) { a.Role = "analyst" }, ErrForbidden},
		{"unknown strategy", func(_ *Actor, c *DecisionCommand) { c.Kind = "unknown" }, ErrUnsupported},
		{"bad interval", func(_ *Actor, c *DecisionCommand) { c.SlotTo = c.SlotFrom }, ErrInvalidCommand},
		{"stale version", func(_ *Actor, c *DecisionCommand) { c.PlanVersion = 16 }, ErrConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, tms, actor, cmd := fixture(ShiftAcceptance)
			tc.edit(&actor, &cmd)
			_, err := s.Confirm(context.Background(), actor, cmd)
			if !errors.Is(err, tc.want) || tms.submits != 0 || tms.repo.op.ID != "" {
				t.Fatalf("error=%v submits=%d operation=%+v", err, tms.submits, tms.repo.op)
			}
		})
	}
}

func TestRepeatAndConflict(t *testing.T) {
	s, tms, actor, cmd := fixture(ShiftAcceptance)
	ctx := context.Background()
	first, err := s.Confirm(ctx, actor, cmd)
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := s.Confirm(ctx, actor, cmd)
	if err != nil || repeat != first || tms.submits != 1 {
		t.Fatalf("repeat=%+v submits=%d error=%v", repeat, tms.submits, err)
	}
	cmd.SlotTo = cmd.SlotTo.Add(time.Hour)
	_, err = s.Confirm(ctx, actor, cmd)
	if !errors.Is(err, ErrConflict) || tms.submits != 1 {
		t.Fatalf("error=%v submits=%d", err, tms.submits)
	}
}

func TestInvalidExternalResult(t *testing.T) {
	for _, result := range []ExternalResult{
		{RequestID: "OP-2", State: Executed, ConfirmedSlotID: "SLOT-8"},
		{RequestID: "OP-1", State: Executed},
	} {
		s, tms, actor, cmd := fixture(ShiftAcceptance)
		tms.submitResult = result
		op, err := s.Confirm(context.Background(), actor, cmd)
		if !errors.Is(err, ErrBadResult) || op.State != Unknown || op.ConfirmedSlotID != "" {
			t.Fatalf("invalid external result accepted: operation=%+v error=%v", op, err)
		}
	}
}

func ExampleDecisionService_Reconcile() {
	s, tms, actor, cmd := fixture(ShiftAcceptance)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tms.cancel = cancel
	tms.submitError = context.DeadlineExceeded
	tms.lookupResult = ExternalResult{RequestID: "OP-1", State: Executed, ConfirmedSlotID: "SLOT-8"}

	op, err := s.Confirm(ctx, actor, cmd)
	fmt.Println(op.State, errors.Is(err, context.DeadlineExceeded))
	op, err = s.Reconcile(context.Background(), op.ID)
	fmt.Println(op.State, op.ConfirmedSlotID, err)
	fmt.Printf("submit=%d lookup=%d\n", tms.submits, tms.lookups)

	// Output:
	// unknown true
	// executed SLOT-8 <nil>
	// submit=1 lookup=1
}
