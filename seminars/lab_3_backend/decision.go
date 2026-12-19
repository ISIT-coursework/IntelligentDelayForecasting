package decision

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type ActionKind string

const (
	ChangePlan      ActionKind = "change_plan"
	ShiftAcceptance ActionKind = "shift_acceptance"
)

type OperationState string

const (
	Created  OperationState = "created"
	Accepted OperationState = "accepted"
	Executed OperationState = "executed"
	Rejected OperationState = "rejected"
	Unknown  OperationState = "unknown"
)

var (
	ErrForbidden      = errors.New("dispatcher role required")
	ErrInvalidCommand = errors.New("invalid decision command")
	ErrUnsupported    = errors.New("unsupported action")
	ErrConflict       = errors.New("plan version or idempotency conflict")
	ErrBadResult      = errors.New("invalid TMS result")
)

type Actor struct {
	ID   string
	Role string
}

type DecisionCommand struct {
	VisitID        string
	PlanVersion    uint64
	IdempotencyKey string
	Kind           ActionKind
	PlannedAt      time.Time
	SlotFrom       time.Time
	SlotTo         time.Time
}

type Request struct {
	VisitID        string
	PlanVersion    uint64
	IdempotencyKey string
	Kind           ActionKind
	PlannedAt      time.Time
	SlotFrom       time.Time
	SlotTo         time.Time
}

type Operation struct {
	ID              string
	ActorID         string
	Request         Request
	State           OperationState
	ConfirmedSlotID string
}

type ExternalResult struct {
	RequestID       string
	State           OperationState
	ConfirmedSlotID string
}

// ActionStrategy prepares the operation payload for one kind of decision.
type ActionStrategy interface {
	Prepare(DecisionCommand) (Request, error)
}

type PlanChangeStrategy struct{}
type AcceptanceShiftStrategy struct{}

func (PlanChangeStrategy) Prepare(cmd DecisionCommand) (Request, error) {
	if cmd.PlannedAt.IsZero() || !cmd.SlotFrom.IsZero() || !cmd.SlotTo.IsZero() {
		return Request{}, fmt.Errorf("%w: provide only PlannedAt", ErrInvalidCommand)
	}
	return Request{
		Kind: ChangePlan, VisitID: cmd.VisitID, PlanVersion: cmd.PlanVersion,
		IdempotencyKey: cmd.IdempotencyKey, PlannedAt: cmd.PlannedAt.UTC(),
	}, nil
}

func (AcceptanceShiftStrategy) Prepare(cmd DecisionCommand) (Request, error) {
	if cmd.SlotFrom.IsZero() || !cmd.SlotTo.After(cmd.SlotFrom) || !cmd.PlannedAt.IsZero() {
		return Request{}, fmt.Errorf("%w: provide an increasing slot interval", ErrInvalidCommand)
	}
	return Request{
		Kind: ShiftAcceptance, VisitID: cmd.VisitID, PlanVersion: cmd.PlanVersion,
		IdempotencyKey: cmd.IdempotencyKey,
		SlotFrom:       cmd.SlotFrom.UTC(), SlotTo: cmd.SlotTo.UTC(),
	}, nil
}

type DecisionRepository interface {
	// Register atomically checks the plan and key and saves a new decision and
	// operation. An equivalent repeat returns the stored operation and false.
	Register(ctx context.Context, actorID string, req Request) (Operation, bool, error)
	Load(ctx context.Context, operationID string) (Operation, error)
	SaveResult(ctx context.Context, operationID string, result ExternalResult) (Operation, error)
}

type TMSClient interface {
	Submit(ctx context.Context, operationID string, req Request) (ExternalResult, error)
	Lookup(ctx context.Context, operationID string) (ExternalResult, error)
}

type DecisionService struct {
	repo       DecisionRepository
	tms        TMSClient
	strategies map[ActionKind]ActionStrategy
}

func NewDecisionService(repo DecisionRepository, tms TMSClient, strategies map[ActionKind]ActionStrategy) *DecisionService {
	registered := make(map[ActionKind]ActionStrategy, len(strategies))
	for kind, strategy := range strategies {
		registered[kind] = strategy
	}
	return &DecisionService{repo: repo, tms: tms, strategies: registered}
}

// Confirm receives a command whose object access was checked by the API.
func (s *DecisionService) Confirm(ctx context.Context, actor Actor, cmd DecisionCommand) (Operation, error) {
	if actor.ID == "" || actor.Role != "dispatcher" {
		return Operation{}, ErrForbidden
	}
	if cmd.VisitID == "" || cmd.PlanVersion == 0 || cmd.IdempotencyKey == "" {
		return Operation{}, ErrInvalidCommand
	}
	strategy := s.strategies[cmd.Kind]
	if strategy == nil {
		return Operation{}, ErrUnsupported
	}
	req, err := strategy.Prepare(cmd)
	if err != nil {
		return Operation{}, err
	}
	op, fresh, err := s.repo.Register(ctx, actor.ID, req)
	if err != nil || !fresh {
		return op, err
	}
	return s.exchange(ctx, op, func() (ExternalResult, error) {
		return s.tms.Submit(ctx, op.ID, op.Request)
	})
}

// Reconcile only looks up a known operation. Lookup does not repeat Submit.
func (s *DecisionService) Reconcile(ctx context.Context, operationID string) (Operation, error) {
	op, err := s.repo.Load(ctx, operationID)
	if err != nil || op.State == Executed || op.State == Rejected {
		return op, err
	}
	return s.exchange(ctx, op, func() (ExternalResult, error) {
		return s.tms.Lookup(ctx, op.ID)
	})
}

func (s *DecisionService) exchange(ctx context.Context, op Operation, call func() (ExternalResult, error)) (Operation, error) {
	result, err := call()
	if err == nil {
		err = validateResult(op, result)
	}
	if err != nil {
		result = ExternalResult{RequestID: op.ID, State: Unknown}
	}
	// A timeout or cancellation of the external call must not cancel the
	// short write that records its unknown outcome.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	saved, saveErr := s.repo.SaveResult(writeCtx, op.ID, result)
	if saveErr != nil {
		return op, errors.Join(err, fmt.Errorf("save TMS result: %w", saveErr))
	}
	return saved, err
}

func validateResult(op Operation, result ExternalResult) error {
	if result.RequestID != op.ID {
		return ErrBadResult
	}
	switch result.State {
	case Accepted, Executed, Rejected, Unknown:
	default:
		return ErrBadResult
	}
	hasSlot := result.ConfirmedSlotID != ""
	expectsSlot := op.Request.Kind == ShiftAcceptance && result.State == Executed
	if hasSlot != expectsSlot {
		return ErrBadResult
	}
	return nil
}
