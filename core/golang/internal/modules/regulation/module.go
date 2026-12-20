package regulation

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	events "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/events/v1"
	store "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/adapters/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/adapters/s3"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/app"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/transport/grpc"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/clock"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/kafka"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/outbox"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/postgres"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/xid"
)

type Module struct {
	Server  grpc.Server
	Storage s3.Store
	Err     error
}

func New(c config.Config, pool *pgxpool.Pool, recipients app.Recipients) Module {
	db := store.Store{Pool: pool, Writer: outbox.Writer{IDs: xid.V7{}, Clock: clock.System{}}, Bucket: c.String("s3.bucket_regulations")}
	files, e := s3.New(c)
	svc := app.Service{DB: db, Recipients: recipients, IDs: xid.V7{}, Clock: clock.System{}, Tx: postgres.Manager{Pool: pool}, Formats: c.Strings("regulation.allowed_formats"), Max: c.Int("regulation.max_index_attempts"), Size: c.Int64("regulation.max_file_bytes"), Timeout: c.Duration("regulation.index_timeout")}
	if e == nil && c.String("s3.access_key") != "" {
		svc.Files = files
	}
	return Module{Server: grpc.Server{Service: svc}, Storage: files, Err: e}
}

func (m Module) Register(g *kafka.ConsumerGroup) {
	g.Handle("idf.events.v1.RegulationIndexCompleted", func(ctx context.Context, _ *events.EventEnvelope, msg proto.Message) error {
		v := msg.(*events.RegulationIndexCompleted)
		return m.Server.Service.Complete(ctx, domain.Result{ID: v.VersionId, Job: v.JobId, Attempt: v.Attempt, Outcome: strings.ToLower(strings.TrimPrefix(v.Outcome.String(), "INDEX_OUTCOME_")), Index: v.IndexName, Chunks: v.ChunkCount, Pages: v.PageCount, SHA: v.Sha256, At: v.CompletedAt.AsTime(), Code: v.ErrorCode, Message: v.ErrorMessage})
	})
}

func (m Module) Allowed(ctx context.Context, recipient string, at time.Time) (map[string]string, error) {
	return m.Server.Service.DB.Allowed(ctx, recipient, at)
}

func (m Module) Report(ctx context.Context, kind, recipient, rec, text string, versions []string) error {
	return m.Server.Service.DB.Report(ctx, domain.Issue{Kind: kind, Recipient: recipient, Recommendation: rec, Description: text, Versions: versions})
}
