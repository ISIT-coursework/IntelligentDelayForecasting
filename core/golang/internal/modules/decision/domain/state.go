package domain

import (
	"crypto/sha256"
	"encoding/json"
	"time"
)

type Change struct {
	Visit    string
	Sequence int32
	Arrival  *time.Time
	Cancel   bool
}
type Parameters struct {
	Changes         []Change
	Start, End      *time.Time
	Reason, Comment string
}
type Command struct {
	Situation, Kind, Recommendation, Outcome, Rationale string
	Plan                                                int64
	Params                                              Parameters
	Citations                                           []string
}

func (c Command) Hash() ([]byte, error) {
	data, e := json.Marshal(c)
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256(data)
	return sum[:], nil
}

type Decision struct {
	Command
	ID, Trip, Visit, Desk, Actor, Key, Operation string
	At                                           time.Time
	Hash                                         []byte
}
type Transition struct {
	From, To, Source, Reason, Message string
	At                                time.Time
}
type Operation struct {
	ID, Decision, Situation, Trip, Visit, Desk, Kind, State, Request, Key, External, Slot, Error, Owner, Trace string
	Payload                                                                                                    []byte
	Revision                                                                                                   int64
	Attempts, Checks                                                                                           int32
	Start, End, Next, Deadline, Completed                                                                      *time.Time
	Created, Updated                                                                                           time.Time
	Transitions                                                                                                []Transition
}
type Update struct {
	State, Reason, External, Slot string
	Start, End                    *time.Time
}

func (u Update) ValidSlot() bool {
	return u.Slot != "" && u.Start != nil && u.End != nil && u.Start.Before(*u.End)
}
func Final(s string) bool        { return s == "confirmed" || s == "rejected" || s == "failed" }
func Reconcilable(s string) bool { return s == "accepted" || s == "pending" || s == "unknown" }
func Next(from, to, source string) string {
	if Final(from) {
		return from
	}
	if from == "prepared" {
		if source == "system" && (to == "sending" || to == "failed") {
			return to
		}
		// Обратный вызов доказывает, что ТМС получила запрос: сверка могла не найти его раньше (гонка с 404).
		if source == "tms_callback" && (to == "accepted" || to == "pending" || to == "confirmed" || to == "rejected") {
			return to
		}
		return from
	}
	if from != "sending" && source == "submit_response" {
		return from
	}
	switch to {
	case "prepared":
		if from == "unknown" && source == "reconciliation" || from == "sending" && source == "submit_response" {
			return to
		}
	case "confirmed", "rejected":
		return to
	case "pending":
		return to
	case "accepted":
		if from != "pending" {
			return to
		}
	case "unknown":
		if from == "sending" || source == "reconciliation" {
			return to
		}
	}
	return from
}
