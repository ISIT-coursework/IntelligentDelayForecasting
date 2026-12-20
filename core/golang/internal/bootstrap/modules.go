package bootstrap

import (
	"context"

	"google.golang.org/grpc"

	advisoryv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/advisory/v1"
	analyticsv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/analytics/v1"
	decisionv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/decision/v1"
	forecastv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/forecast/v1"
	identityv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/identity/v1"
	integrationv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/integration/v1"
	monitoringv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/monitoring/v1"
	regulationv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/regulation/v1"
	tripv1 "github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/gen/go/idf/trip/v1"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/advisory"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/decision"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/forecast"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/monitoring"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/trip"
)

func register(s *grpc.Server, auth identityv1.AuthServiceServer, trips trip.Module, fc forecast.Module, mon monitoring.Module, dec decision.Module, reg regulation.Module, adv advisory.Module, reports analyticsv1.AnalyticsServiceServer) {
	identityv1.RegisterAuthServiceServer(s, auth)
	tripv1.RegisterTripServiceServer(s, trips.Server)
	forecastv1.RegisterForecastServiceServer(s, fc.Server)
	dec.Server.Service.Advisory = adv
	dec.Server.Advisory = adv.Server
	mon.Server.Advisory = adv.Server
	mon.Server.Decisions = dec.Server
	monitoringv1.RegisterSituationServiceServer(s, mon.Server)
	advisoryv1.RegisterAdvisoryServiceServer(s, adv.Server)
	decisionv1.RegisterDecisionServiceServer(s, dec.Server)
	regulationv1.RegisterRegulationServiceServer(s, reg.Server)
	analyticsv1.RegisterAnalyticsServiceServer(s, reports)
	integrationv1.RegisterTmsIntegrationServiceServer(s, tmsAPI{TmsIntegrationServiceServer: trips.Server, updates: dec.Server})
	integrationv1.RegisterTelematicsIntegrationServiceServer(s, trips.Server)
}

type tmsAPI struct {
	integrationv1.TmsIntegrationServiceServer
	updates interface {
		PublishOperationUpdates(context.Context, *integrationv1.PublishOperationUpdatesRequest) (*integrationv1.PublishOperationUpdatesResponse, error)
	}
}

func (s tmsAPI) PublishOperationUpdates(ctx context.Context, r *integrationv1.PublishOperationUpdatesRequest) (*integrationv1.PublishOperationUpdatesResponse, error) {
	return s.updates.PublishOperationUpdates(ctx, r)
}
