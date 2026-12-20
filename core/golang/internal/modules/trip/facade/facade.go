package facade

import "time"

type Trip struct {
	ID, External, Desk, Status, Start, Customer, Supplier, Provider, Origin, Snapshot string
	Revision, Version                                                                 int64
	Received, AsOf, Started                                                           time.Time
	Distance, Lat, Lon                                                                float64
	Observed                                                                          *time.Time
	Stale, HasSnapshot                                                                bool
	Visits                                                                            []Visit
}
type Visit struct {
	ID, External, Recipient, Point, Code, Name, Status, Location, Zone, Arrival, Slot string
	Sequence                                                                          int32
	Planned                                                                           time.Time
	Lat, Lon                                                                          float64
}
