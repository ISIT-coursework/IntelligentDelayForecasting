# Каталог API

Источник — proto; таблица связывает RPC с use case и правилами области доступа. D = DISPATCHER,
A = ANALYST, TMS = TMS_INTEGRATION, TEL = TELEMATICS_INTEGRATION.

«Область»: **desk** — объект через рейс должен принадлежать участку диспетчера (аналитику — любой);
**published** — диспетчеру видны только PUBLISHED-версии; **—** — без объектной проверки.

| RPC | HTTP | Роли | Область | Use case (`modules/<m>/app`) | Требования |
| --- | --- | --- | --- | --- | --- |
| AuthService.Login | POST /v1/auth/login | public | — | identity `Login` | IM-04 |
| AuthService.Logout | POST /v1/auth/logout | D, A | — | identity `Logout` | |
| AuthService.GetCurrentUser | GET /v1/auth/me | D, A | — | identity `GetCurrentUser` | |
| TripService.ListTrips | GET /v1/trips | D, A | desk (фильтр) | trip `ListTrips` | FR-05 (прочие рейсы) |
| TripService.GetTrip | GET /v1/trips/{trip_id} | D, A | desk | trip `GetTrip` | FR-02, R-07 |
| TripService.ListPlanVersions | GET /v1/trips/{trip_id}/plan-versions | D, A | desk | trip `ListPlanVersions` | FR-01 |
| TripService.GetPlanVersion | GET /v1/trips/{trip_id}/plan-versions/{version} | D, A | desk | trip `GetPlanVersion` | FR-13 |
| TripService.ListPositions | GET /v1/trips/{trip_id}/positions | D, A | desk | trip `ListPositions` | |
| TripService.GetSnapshot | GET /v1/snapshots/{snapshot_id} | D, A | desk (через рейс снимка) | trip `GetSnapshot` | FR-13, S-03 |
| TripService.ListRecipients | GET /v1/recipients | D, A | — | trip `ListRecipients` | U-10 |
| ForecastService.GetTripForecast | GET /v1/trips/{trip_id}/forecast | D, A | desk | forecast `GetTripForecast` | FR-03, FR-04, R-05 |
| ForecastService.ListVisitPredictions | GET /v1/trips/{trip_id}/visits/{visit_id}/predictions | D, A | desk | forecast `ListVisitPredictions` | S-04 |
| ForecastService.RefreshTripForecast | POST /v1/trips/{trip_id}/forecast/refresh | D | desk | forecast `RefreshTripForecast` → `trip/facade.CreateSnapshot` | FR-03 |
| SituationService.ListSituations | GET /v1/situations | D, A | desk (фильтр) | monitoring `ListSituations` | FR-05, U-10, P-01 |
| SituationService.GetSituationCard | GET /v1/situations/{situation_id} | D, A | desk | monitoring `GetSituationCard` | U-02, U-04, P-02 |
| RegulationService.CreateDocument | POST /v1/regulations | A | — | regulation `CreateDocument` | FR-06 |
| RegulationService.ListDocuments | GET /v1/regulations | D, A | — | regulation `ListDocuments` | |
| RegulationService.GetDocument | GET /v1/regulations/{document_id} | D, A | — | regulation `GetDocument` | |
| RegulationService.UploadVersion | POST /v1/regulations/{document_id}/versions | A | — | regulation `UploadVersion` | FR-06, IF-08, PH-08 |
| RegulationService.ListVersions | GET /v1/regulations/{document_id}/versions | D, A | published | regulation `ListVersions` | |
| RegulationService.GetVersion | GET …/versions/{version_id} | D, A | published | regulation `GetVersion` | |
| RegulationService.DownloadVersionFile | GET …/versions/{version_id}/file | D, A | published | regulation `DownloadVersionFile` | P-07, U-03 |
| RegulationService.PublishVersion | POST …/versions/{version_id}/publish | A | — | regulation `PublishVersion` | FR-06, FR-15 |
| RegulationService.RejectVersion | POST …/versions/{version_id}/reject | A | — | regulation `RejectVersion` | |
| RegulationService.WithdrawVersion | POST …/versions/{version_id}/withdraw | A | — | regulation `WithdrawVersion` | FR-07 |
| RegulationService.RetryIndexing | POST …/versions/{version_id}/reindex | A | — | regulation `RetryIndexing` | R-10 |
| RegulationService.ListIssues | GET /v1/regulation-issues | A | — | regulation `ListIssues` | ТЗ 3.2.4.3 |
| RegulationService.ResolveIssue | POST /v1/regulation-issues/{issue_id}/resolve | A | — | regulation `ResolveIssue` | |
| AdvisoryService.CreateRecommendation | POST /v1/situations/{situation_id}/recommendations | D | desk | advisory `CreateRecommendation` | FR-08, P-04, R-06 |
| AdvisoryService.ListRecommendations | GET /v1/situations/{situation_id}/recommendations | D, A | desk | advisory `ListRecommendations` | |
| AdvisoryService.GetRecommendation | GET /v1/recommendations/{recommendation_id} | D, A | desk (через ситуацию) | advisory `GetRecommendation` | U-03 |
| AdvisoryService.AskRegulations | POST /v1/regulation-answers | D, A | — | advisory `AskRegulations` | FR-07, IM-06 |
| AdvisoryService.SearchRegulations | POST /v1/regulation-search | D, A | — | advisory `SearchRegulations` | FR-07 |
| DecisionService.RecordDecision | POST /v1/situations/{situation_id}/decisions | D | desk | decision `RecordDecision` | FR-09–11, R-03, P-05 |
| DecisionService.GetDecision | GET /v1/decisions/{decision_id} | D, A | desk | decision `GetDecision` | |
| DecisionService.ListDecisions | GET /v1/decisions | D, A | desk | decision `ListDecisions` | |
| DecisionService.GetOperation | GET /v1/tms-operations/{operation_id} | D, A | desk | decision `GetOperation` | FR-12, U-05 |
| DecisionService.ListOperations | GET /v1/tms-operations | D, A | desk (фильтр) | decision `ListOperations` | |
| DecisionService.ReconcileOperation | POST /v1/tms-operations/{operation_id}/reconcile | D | desk | decision `ReconcileOperation` | R-02 |
| DecisionService.GetDecisionTrace | GET /v1/decisions/{decision_id}/trace | D, A | desk | decision `GetDecisionTrace` | FR-13, S-03 |
| AnalyticsService.GetDelayOverview | GET /v1/analytics/delay-overview | A | — | analytics `GetDelayOverview` | FR-14, P-10 |
| AnalyticsService.GetPredictionQuality | GET /v1/analytics/prediction-quality | A | — | analytics `GetPredictionQuality` | FR-14 |
| AnalyticsService.ListVisitRecords | GET /v1/analytics/visit-records | A | — | analytics `ListVisitRecords` | FR-14 |
| TmsIntegrationService.PublishTripPlans | POST /v1/integrations/tms/trip-plans | TMS | — | trip `IngestTripPlans` | FR-01, FR-02, R-04, P-08, IF-02/03/06 |
| TmsIntegrationService.PublishVisitEvents | POST /v1/integrations/tms/visit-events | TMS | — | trip `IngestVisitEvents` | R-04 |
| TmsIntegrationService.PublishOperationUpdates | POST /v1/integrations/tms/operation-updates | TMS | — | decision `ApplyOperationUpdates` | FR-12, IF-05, IF-07, R-04 |
| TelematicsIntegrationService.PublishPositions | POST /v1/integrations/telematics/positions | TEL | — | trip `IngestPositions` | |

## Пагинация и сортировка (по умолчанию)

| RPC | Порядок |
| --- | --- |
| ListTrips | `updated_at DESC, id DESC` |
| ListSituations | `priority_score DESC, planned_arrival_utc ASC, id ASC` |
| ListPlanVersions | `version DESC` |
| ListPositions | `observed_at DESC` |
| ListVisitPredictions | `accepted_at DESC` |
| ListDocuments | `updated_at DESC` |
| ListVersions | `number DESC` |
| ListIssues | `detected_at DESC` |
| ListRecommendations, ListDecisions | `created_at DESC` / `decided_at DESC` |
| ListOperations | `updated_at DESC` |
| ListVisitRecords | `planned_arrival ASC, visit_id ASC` |
| ListRecipients | `code ASC` |

## Признаки трассировки

RPC, размеченные `(idf.observability.v1.trace)` ([tracing.md](../04-infrastructure/tracing.md), D-24). Остальные:
`critical=false`, `slow_threshold = tracing.default_slow_threshold` (2 с, P-01/P-02/P-05/P-07).

| RPC | critical | slow_threshold | Основание |
| --- | --- | --- | --- |
| DecisionService.RecordDecision | да | 2 с | FR-09, P-05 |
| DecisionService.ReconcileOperation | да | 10 с | FR-12, вызов ТМС |
| AdvisoryService.CreateRecommendation | да | 15 с | FR-08, P-04 |
| AdvisoryService.AskRegulations | — | 15 с | P-04 |
| AdvisoryService.SearchRegulations | — | 3 с | `advisory.search_timeout` |
| RegulationService.UploadVersion | да | 10 с | FR-06, файл до 10 МБ |
| RegulationService.PublishVersion, WithdrawVersion | да | 2 с | FR-06, R-10 |
| TmsIntegrationService.PublishOperationUpdates | да | 2 с | FR-12, IF-07 |
| TmsIntegrationService.PublishTripPlans | — | 30 с | P-08 (пакет) |
| AnalyticsService.* | — | 5 с | P-10 |
