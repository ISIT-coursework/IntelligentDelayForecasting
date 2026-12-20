package gateway

import (
	"context"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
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
)

var services = map[string]func(context.Context, *runtime.ServeMux, *grpc.ClientConn) error{
	"idf.identity.v1.AuthService":                     identityv1.RegisterAuthServiceHandler,
	"idf.trip.v1.TripService":                         tripv1.RegisterTripServiceHandler,
	"idf.forecast.v1.ForecastService":                 forecastv1.RegisterForecastServiceHandler,
	"idf.monitoring.v1.SituationService":              monitoringv1.RegisterSituationServiceHandler,
	"idf.advisory.v1.AdvisoryService":                 advisoryv1.RegisterAdvisoryServiceHandler,
	"idf.decision.v1.DecisionService":                 decisionv1.RegisterDecisionServiceHandler,
	"idf.regulation.v1.RegulationService":             regulationv1.RegisterRegulationServiceHandler,
	"idf.analytics.v1.AnalyticsService":               analyticsv1.RegisterAnalyticsServiceHandler,
	"idf.integration.v1.TmsIntegrationService":        integrationv1.RegisterTmsIntegrationServiceHandler,
	"idf.integration.v1.TelematicsIntegrationService": integrationv1.RegisterTelematicsIntegrationServiceHandler,
}

func Register(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error {
	for _, register := range services {
		if e := register(ctx, mux, conn); e != nil {
			return e
		}
	}
	return nil
}
