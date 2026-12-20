package xid

import "github.com/google/uuid"

type (
	ID        [16]byte
	Generator interface{ New() ID }
	V7        struct{}
)

func (V7) New() ID               { return ID(uuid.Must(uuid.NewV7())) }
func Parse(s string) (ID, error) { u, e := uuid.Parse(s); return ID(u), e }
func (i ID) String() string      { return uuid.UUID(i).String() }
