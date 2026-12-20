package domain

import "testing"

func TestAccount(t *testing.T) {
	for _, c := range []struct {
		login, role string
		desks       []string
		ok          bool
	}{
		{"driver", "dispatcher", nil, false}, {"driver", "dispatcher", []string{"A"}, true}, {"driver", "analyst", []string{"A"}, false}, {"a", "analyst", nil, false}, {"report", "analyst", nil, true}, {"report", "admin", nil, false},
	} {
		if ValidAccount(c.login, c.role, c.desks) != c.ok {
			t.Fatal(c)
		}
	}
}
