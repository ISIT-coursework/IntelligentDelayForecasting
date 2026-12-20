package apperr

type Kind uint8

const (
	KindInvalid Kind = iota + 1
	KindUnauthenticated
	KindForbidden
	KindNotFound
	KindConflict
	KindPrecondition
	KindTooLarge
	KindUnavailable
	KindTimeout
	KindInternal
	KindRateLimit
)

type (
	FieldViolation struct{ Field, Code, Message string }
	Error          struct {
		Kind          Kind
		Code, Message string
		Fields        []FieldViolation
		Metadata      map[string]any
		cause         error
	}
)

func New(k Kind, c, m string) *Error         { return &Error{Kind: k, Code: c, Message: m} }
func (e Error) With(m map[string]any) *Error { e.Metadata = m; return &e }
func (e Error) Wrap(c error) *Error          { e.cause = c; return &e }
func (e *Error) Error() string               { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error               { return e.cause }
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && e.Code == other.Code
}
