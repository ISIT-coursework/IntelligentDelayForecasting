package timeparse

import (
	"time"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/apperr"
)

type SourceTime struct {
	UTC       time.Time
	Zone, Raw string
}

func ParseSourceTime(value, defaultZone string) (SourceTime, error) {
	t, e := time.Parse(time.RFC3339Nano, value)
	if e != nil {
		return SourceTime{}, apperr.New(apperr.KindInvalid, "invalid_time_format", "Укажите время со смещением UTC").Wrap(e)
	}
	return SourceTime{t.UTC(), defaultZone, value}, nil
}
