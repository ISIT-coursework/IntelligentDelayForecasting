package config

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Setenv("IDF_POSTGRES__DSN", "private-value")
	t.Setenv("IDF_FORECAST__RISK_THRESHOLD", "0.7")
	c, e := Load("../../../configs/config.example.yaml")
	if e != nil {
		t.Fatal(e)
	}
	if c.String("postgres.dsn") != "private-value" || c.Float64("forecast.risk_threshold") != .7 {
		t.Fatal("env")
	}
	var b bytes.Buffer
	slog.New(slog.NewJSONHandler(&b, nil)).InfoContext(t.Context(), "config", "cfg", c)
	if strings.Contains(b.String(), "private-value") {
		t.Fatal("секрет в журнале")
	}
	t.Setenv("IDF_FORECAST__RISK_THRESHOLD", "-0.2")
	if _, e = Load("../../../configs/config.example.yaml"); e == nil {
		t.Fatal("порог")
	}
}
