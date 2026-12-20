package config

import (
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Config struct{ *koanf.Koanf }

var secrets = []string{"postgres.dsn", "kafka.sasl.password", "s3.access_key", "s3.secret_key", "clickhouse.dsn", "decision.tms.api_key", "notification.telegram.bot_token"}

func (c Config) LogValue() slog.Value {
	return slog.GroupValue(slog.String("env", c.String("app.env")), slog.String("level", c.String("logger.level")))
}

func Load(path string) (Config, error) {
	c := Config{koanf.New(".")}
	if e := c.Load(file.Provider(path), yaml.Parser()); e != nil {
		return Config{}, fmt.Errorf("не удалось прочитать YAML %s", path)
	}
	for _, k := range secrets {
		if c.String(k) != "" {
			return Config{}, fmt.Errorf("%s задаётся только через окружение", k)
		}
	}
	if e := c.Load(env.ProviderWithValue("IDF_", ".", func(k, v string) (string, any) {
		key := strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(k, "IDF_")), "__", ".")
		if _, ok := c.Get(key).([]any); ok {
			if v == "" {
				return key, []string{}
			}
			return key, strings.Split(v, ",")
		}
		return key, v
	}), nil); e != nil {
		return Config{}, e
	}
	return c, c.validate()
}

func (c Config) validate() error {
	bad := func(k string) error { return fmt.Errorf("некорректная настройка %s", k) }
	switch c.String("app.env") {
	case "local":
	case "stand", "production":
		for _, k := range secrets {
			if k == "notification.telegram.bot_token" && !c.Bool("notification.enabled") {
				continue
			}
			if c.String(k) == "" {
				return bad(k)
			}
		}
	default:
		return bad("app.env")
	}
	for _, k := range []string{"forecast.risk_threshold", "tracing.sampler.ratio"} {
		v, e := strconv.ParseFloat(c.String(k), 64)
		if e != nil || math.IsNaN(v) || v < 0 || v > 1 {
			return bad(k)
		}
	}
	if c.Int("monitoring.close_threshold") >= c.Int("monitoring.open_threshold") {
		return bad("monitoring.close_threshold")
	}
	switch c.String("forecast.mode") {
	case "kafka":
	case "http_bridge":
		if c.String("forecast.bridge.base_url") == "" {
			return bad("forecast.bridge.base_url")
		}
	default:
		return bad("forecast.mode")
	}
	for _, k := range []string{"analytics.max_period_days", "postgres.max_conns", "http.body_limit_bytes", "grpc.max_recv_bytes", "identity.login_rate_limit.attempts", "identity.password_min_length", "tracing.batch.max_queue", "tracing.batch.max_export_batch"} {
		if c.Int(k) <= 0 {
			return bad(k)
		}
	}
	if _, e := time.LoadLocation(c.String("app.default_time_zone")); e != nil {
		return bad("app.default_time_zone")
	}
	if c.Int("postgres.max_conns") < 2 {
		return bad("postgres.max_conns")
	}
	if len(c.Strings("decision.tms.reconcile_backoff")) == 0 {
		return bad("decision.tms.reconcile_backoff")
	}
	for _, k := range []string{"trip.positions_retention", "clickhouse.query_timeout", "shutdown.timeout", "monitoring.rescore_interval", "decision.tms.request_timeout", "decision.submit_inline_timeout", "http.request_timeouts.default", "forecast.bridge.timeout"} {
		if c.Duration(k) <= 0 {
			return bad(k)
		}
	}
	for _, k := range c.Keys() {
		if strings.HasSuffix(k, "backoff") {
			for _, s := range c.Strings(k) {
				if d, e := time.ParseDuration(s); e != nil || d <= 0 {
					return bad(k)
				}
			}
			continue
		}
		for _, suffix := range []string{"timeout", "interval", "ttl", "within", "retention", "cooldown", "stale_after", "lease_margin", "max_trace_duration", "slow_threshold", "login_rate_limit.window"} {
			if strings.HasSuffix(k, suffix) || strings.HasPrefix(k, "http.request_timeouts.") {
				d, e := time.ParseDuration(c.String(k))
				if e != nil || d < 0 || (d == 0 && k != "identity.auth_cache_ttl") {
					return bad(k)
				}
				break
			}
		}
	}
	return nil
}
