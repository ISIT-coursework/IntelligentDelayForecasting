package tx

import "context"

type Manager interface {
	WithinTx(context.Context, func(context.Context) error) error
}
