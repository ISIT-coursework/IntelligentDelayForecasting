package domain

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"time"
)

type Instant struct {
	UTC       time.Time
	Zone, Raw string
}

func (i *Instant) Parse() bool {
	v, e := time.Parse(time.RFC3339Nano, i.Raw)
	i.UTC = v.UTC()
	return e == nil
}

type Location struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Zone string  `json:"time_zone"`
}
type (
	Window struct{ Start, End time.Time }
	Slot   struct {
		External, Operation string
		Window              Window
		Confirmed           time.Time
	}
)

type (
	Recipient struct{ ID, Code, Name, Point string }
	Fact      struct {
		ID, Type string
		At       Instant
		Received time.Time
	}
)

type Visit struct {
	ID, External, Status string
	Seq                  int32
	Recipient            Recipient
	Location             Location
	Arrival              Instant
	Window               *Window
	Slot                 *Slot
	Facts                []Fact
}
type Plan struct {
	Event, External, Desk, Status, Customer, Supplier, Provider string
	Revision                                                    int64
	Origin                                                      Location
	Distance                                                    float64
	Start                                                       Instant
	Visits                                                      []Visit
}
type Position struct {
	Lat, Lon float64
	Provider string
	Observed Instant
	Received time.Time
}
type Trip struct {
	ID, DeskID                 string
	Plan                       Plan
	Version                    int64
	Received, Created, Updated time.Time
	Count                      int32
	Last                       *Position
	Stale                      bool
}
type Version struct {
	Number, Revision    int64
	Source, Event, Hash string
	Received            time.Time
	Visits              []Visit
}
type Snapshot struct {
	ID, TripID, Reason, Hash string
	Version                  int64
	At                       time.Time
	Plan                     Plan
	Position                 *Position
}

func (p *Plan) Normalize() string {
	if !p.Start.Parse() {
		return "invalid_time_format"
	}
	slices.SortFunc(p.Visits, func(a, b Visit) int { return cmp.Compare(a.Seq, b.Seq) })
	ids := map[string]bool{}
	for i := range p.Visits {
		v := &p.Visits[i]
		if i > 0 && p.Visits[i-1].Seq == v.Seq {
			return "duplicate_visit_sequence"
		}
		if int(v.Seq) != i+1 {
			return "sequence_gap"
		}
		if ids[v.External] {
			return "duplicate_external_visit_id"
		}
		ids[v.External] = true
		if !v.Arrival.Parse() || !validWindow(v.Window) || v.Slot != nil && !validWindow(&v.Slot.Window) {
			return "invalid_time_format"
		}
	}
	return ""
}
func validWindow(w *Window) bool { return w == nil || !w.Start.IsZero() && w.End.After(w.Start) }
func Digest(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

// PlanDigest — отпечаток плановых полей посещения. Статус, факты, идентификаторы и время подтверждения
// слота не входят: они меняются без изменения плана. Время приводится к UTC.
func (v Visit) PlanDigest() ([]byte, error) {
	type window struct{ Start, End time.Time }
	norm := func(w *Window) *window {
		if w == nil {
			return nil
		}
		return &window{w.Start.UTC(), w.End.UTC()}
	}
	type slot struct {
		External string
		Window   *window
	}
	var s *slot
	if v.Slot != nil {
		s = &slot{v.Slot.External, norm(&v.Slot.Window)}
	}
	return Digest(struct {
		External, Code, Name, Point, Zone string
		Seq                               int32
		Location                          Location
		Arrival                           time.Time
		Window                            *window
		Slot                              *slot
	}{v.External, v.Recipient.Code, v.Recipient.Name, v.Recipient.Point, v.Arrival.Zone, v.Seq, v.Location, v.Arrival.UTC.UTC(), norm(v.Window), s})
}

func (p Plan) Hash() ([]byte, error) {
	p.Event = ""
	p.Revision = 0
	p.Start.Raw = ""
	p.Visits = slices.Clone(p.Visits)
	for i := range p.Visits {
		p.Visits[i].Arrival.Raw = ""
	}
	return Digest(p)
}

func Result(previous, revision int64, oldHash, hash []byte) (string, bool) {
	switch {
	case previous == 0:
		return "created", true
	case revision < previous:
		return "stale", false
	case revision == previous:
		if bytes.Equal(oldHash, hash) {
			return "duplicate", false
		}
		return "invalid", false
	default:
		return "updated", !bytes.Equal(oldHash, hash)
	}
}

func Next(status, event string) string {
	if status != "pending" && status != "arrived" {
		return status
	}
	switch event {
	case "arrived", "unloading_started":
		return "arrived"
	case "departed":
		return "completed"
	case "cancelled":
		return "cancelled"
	case "skipped":
		if status == "pending" {
			return "skipped"
		}
	}
	return status
}
