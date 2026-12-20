package advisory

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	store "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/adapters/rag"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory/transport/grpc"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/httpclient"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct{ Server grpc.Server }

func New(c config.Config, pool *pgxpool.Pool, trips app.Trips, recipients app.Recipients, fc app.Forecast, mon app.Situations, reg app.Regulations, metrics *httpclient.Metrics) Module {
	client := rag.Client{Base: c.String("advisory.rag_base_url"), HTTP: httpclient.New("rag", 0, metrics), Answer: c.Duration("advisory.answer_timeout"), Search: c.Duration("advisory.search_timeout")}
	svc := app.Service{Trips: trips, Recipients: recipients, Forecast: fc, Situations: mon, Regulations: reg, RAG: client, DB: store.Store{Pool: pool, IDs: xid.V7{}}, Clock: clock.System{}, IDs: xid.V7{}, Tx: postgres.Manager{Pool: pool}, Top: c.Int("advisory.default_top_k"), Question: c.String("advisory.default_question_template")}
	return Module{Server: grpc.Server{Service: svc}}
}

func (m Module) Basis(ctx context.Context, id string) (string, []string, error) {
	r, e := m.Server.Service.Get(ctx, id)
	if e != nil {
		return "", nil, e
	}
	var ids []string
	for _, v := range r.Citations {
		ids = append(ids, v.ID)
	}
	return r.Situation, ids, nil
}
