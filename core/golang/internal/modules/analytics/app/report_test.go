package app

import (
	"errors"
	"testing"
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

func TestPeriod(t *testing.T) {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		n    int
		code string
	}{{-1, "period_invalid"}, {0, ""}, {365, ""}, {366, "period_too_long"}} {
		e := (Filter{From: start, To: start.AddDate(0, 0, tc.n)}).Validate(366)
		var a *apperr.Error
		if tc.code == "" && e != nil || tc.code != "" && (!errors.As(e, &a) || a.Code != tc.code) {
			t.Errorf("%d: %v", tc.n, e)
		}
	}
}
