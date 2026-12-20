package domain

import (
	"strings"
	"time"
)

type Citation struct {
	ID, Document, Version, Label, Title, Section, Text string
	Path                                               []string
}
type Action struct {
	Kind, Description, Condition string
	IDs                          []string
}
type Answer struct {
	Status, Text, Request, Model string
	Citations                    []Citation
	Actions                      []Action
	Missing, Warnings            []string
	Discarded                    int32
}
type Recommendation struct {
	Answer
	ID, Situation, Trip, Visit, Prediction, Snapshot, Question, Actor string
	Version                                                           int64
	Created                                                           time.Time
	Latency                                                           int64
}
type Query struct {
	Text, Recipient, Code string
	AsOf                  time.Time
	Shipment              map[string]any
	Top                   int
}

func kind(text string) string {
	t := strings.ToLower(text)
	for _, group := range []struct {
		name  string
		parts []string
	}{{"reception_reschedule", []string{"перенос", "слот", "окно"}}, {"plan_change", []string{"план", "маршрут", "порядок"}}, {"notify_recipient", []string{"уведом", "сообщ"}}} {
		for _, part := range group.parts {
			if strings.Contains(t, part) {
				return group.name
			}
		}
	}
	return "other"
}

func (a *Answer) Filter(allowed map[string]string) {
	seen := map[string]bool{}
	var sources []Citation
	var actions []Action
	for _, c := range a.Citations {
		if c.ID == "" || seen[c.ID] || c.Document == "" || allowed[c.Version] != c.Document {
			a.Discarded++
			continue
		}
		seen[c.ID] = true
		sources = append(sources, c)
	}
	for _, v := range a.Actions {
		var ids []string
		for _, id := range v.IDs {
			if seen[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			v.Kind = kind(v.Description)
			v.IDs = ids
			actions = append(actions, v)
		}
	}
	a.Citations = sources
	a.Actions = actions
	if a.Status == "answered" {
		a.Status = "grounded"
	}
	if len(sources) == 0 {
		a.Text = ""
		if a.Status == "grounded" {
			a.Status = "no_sources"
		}
	}
}
