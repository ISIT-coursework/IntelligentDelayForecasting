package timeparse

import "testing"

func TestOffset(t *testing.T) {
	if _, err := ParseSourceTime("2026-01-01T10:00:00", "Europe/Moscow"); err == nil {
		t.Fatal("нет смещения")
	}
	v, e := ParseSourceTime("2026-01-01T10:00:00+03:00", "Europe/Moscow")
	if e != nil || v.UTC.Hour() != 7 {
		t.Fatal(v, e)
	}
}
