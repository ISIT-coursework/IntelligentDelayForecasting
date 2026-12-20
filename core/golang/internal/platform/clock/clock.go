package clock

import "time"

type (
	Clock  interface{ Now() time.Time }
	System struct{}
)

func (System) Now() time.Time { return time.Now().UTC() }
