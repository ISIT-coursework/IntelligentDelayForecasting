package domain

import "testing"

func TestTransition(t *testing.T) {
	for _, v := range [][4]string{{"sending", "unknown", "submit_response", "unknown"}, {"sending", "prepared", "submit_response", "prepared"}, {"unknown", "prepared", "submit_response", "unknown"}, {"unknown", "prepared", "reconciliation", "prepared"}, {"accepted", "prepared", "reconciliation", "accepted"}, {"pending", "accepted", "tms_callback", "pending"}, {"sending", "confirmed", "tms_callback", "confirmed"}, {"accepted", "pending", "reconciliation", "pending"}, {"pending", "rejected", "tms_callback", "rejected"}} {
		if n := Next(v[0], v[1], v[2]); n != v[3] {
			t.Fatal(v, n)
		}
	}
	// Сверка вернула операцию в PREPARED (404), затем пришёл обратный вызов ТМС — он применяется.
	for _, to := range []string{"accepted", "pending", "confirmed", "rejected"} {
		if n := Next("prepared", to, "tms_callback"); n != to {
			t.Fatal("prepared", to, n)
		}
	}
	for _, v := range [][2]string{{"unknown", "tms_callback"}, {"sending", "tms_callback"}, {"confirmed", "reconciliation"}, {"confirmed", "submit_response"}} {
		if n := Next("prepared", v[0], v[1]); n != "prepared" {
			t.Fatal("prepared", v, n)
		}
	}
	for _, from := range []string{"confirmed", "rejected", "failed"} {
		for _, to := range []string{"prepared", "sending", "accepted", "pending", "unknown", "confirmed", "rejected", "failed"} {
			if Next(from, to, "tms_callback") != from {
				t.Fatal(from, to)
			}
		}
	}
}
