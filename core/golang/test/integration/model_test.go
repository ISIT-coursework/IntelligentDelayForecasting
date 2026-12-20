//go:build realml

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
)

type output struct{ msg outbox.Message }

func (o *output) Send(_ context.Context, m outbox.Message) error { o.msg = m; return nil }
func TestRealML(t *testing.T) {
	const base = "http://127.0.0.1:8001"
	t.Setenv("IDF_FORECAST__BRIDGE__BASE_URL", base)
	cfg, e := config.Load("../../configs/config.example.yaml")
	if e != nil {
		t.Fatal(e)
	}
	var dst output
	bridge := forecast.New(cfg, nil, nil, nil).Bridge(&dst)
	for _, sample := range []string{"predict", "high_risk"} {
		t.Run(sample, func(t *testing.T) {
			b, err := os.ReadFile("../../../../ml-rag/TruckDelayPrediction/examples/" + sample + ".json")
			if err != nil {
				t.Fatal(err)
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/v1/predict", bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var reference struct {
				P *float64 `json:"delay_probability"`
			}
			if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&reference) != nil || reference.P == nil {
				t.Fatal(res.Status)
			}
			f := new(events.VisitFeatures)
			if err = protojson.Unmarshal(b, f); err != nil {
				t.Fatal(err)
			}
			err = bridge(t.Context(), &events.EventEnvelope{}, &events.VisitPredictionRequested{TripId: f.TripId, VisitId: f.VisitId, Features: f, ExpiresAt: timestamppb.New(time.Now().Add(10 * time.Second))})
			if err != nil {
				t.Fatal(err)
			}
			env := new(events.EventEnvelope)
			if err = protojson.Unmarshal(dst.msg.Value, env); err != nil {
				t.Fatal(err)
			}
			got := new(events.VisitPredictionProduced)
			if err = env.Payload.UnmarshalTo(got); err != nil {
				t.Fatal(err)
			}
			if got.Outcome != events.PredictionOutcome_PREDICTION_OUTCOME_SUCCEEDED || got.ModelVersion != "v2" || len(got.ModelSha256) != 64 || math.Abs(got.DelayProbability-*reference.P) > 1e-6 || (got.DelayProbability >= 0.53) != (sample == "high_risk") {
				t.Fatal(got)
			}
		})
	}
}
