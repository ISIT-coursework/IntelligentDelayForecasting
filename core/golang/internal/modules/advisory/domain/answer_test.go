package domain

import "testing"

func TestFilter(t *testing.T) {
	v := Answer{Status: "answered", Text: "ответ", Citations: []Citation{{ID: "C1", Document: "d", Version: "v"}, {ID: "C2", Document: "other", Version: "v"}}, Actions: []Action{{Description: "перенос", IDs: []string{"C1", "C2"}}, {IDs: []string{"C2"}}}}
	v.Filter(map[string]string{"v": "d"})
	if v.Status != "grounded" || v.Discarded != 1 || len(v.Actions) != 1 || len(v.Actions[0].IDs) != 1 || v.Actions[0].Kind != "reception_reschedule" {
		t.Fatal(v)
	}
	v.Status = "answered"
	v.Filter(nil)
	if v.Text != "" || v.Status != "no_sources" || len(v.Actions) > 0 {
		t.Fatal(v)
	}
}
