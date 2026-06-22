package http

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"oryn/internal/audit"
	"oryn/internal/config"
	appMiddleware "oryn/internal/http/middleware"
	"oryn/internal/http/handlers"
	"oryn/internal/providers"
	"oryn/internal/services"
)

func NewRouter(db *sql.DB, cfg config.Config) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	// Dependencies
	auditLogger     := audit.New(db)
	provider        := providers.NewSmileID(cfg.SmileAPIKey, cfg.SmileAPISecret, cfg.SmileWebhookSecret, cfg.SmilePartnerID)
	verificationSvc := services.NewVerificationService(db, provider, auditLogger)
	amlSvc          := services.NewAMLService(db, auditLogger, cfg.SmileAPIKey, cfg.SmilePartnerID)
	kybSvc          := services.NewKYBService(db, auditLogger, cfg.SmileAPIKey, cfg.SmilePartnerID)
	policySvc       := services.NewPolicyService(db, auditLogger)
	walletSvc       := services.NewWalletService(db, auditLogger)
	meteringSvc     := services.NewMeteringService(db)
	profileSvc      := services.NewIdentityProfileService(db, auditLogger)
	workflowSvc     := services.NewWorkflowService(db, auditLogger, amlSvc, kybSvc)
	routingSvc      := services.NewRoutingService(db, auditLogger)
	stellarSvc      := services.NewStellarMonitor(db, auditLogger)
	authMiddleware  := appMiddleware.NewAuth(db)

	// Public
	r.Post("/organizations", handlers.NewOrgHandler(db).Create)
	r.Post("/apikeys", handlers.NewAPIKeyHandler(db).Create)

	// Webhook
	r.Post("/webhooks/smileid", handlers.NewWebhookHandler(verificationSvc).SmileID)

	// Protected
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)

		// Phase 0 — KYC
		r.Post("/verifications", handlers.NewVerificationHandler(verificationSvc).Create)
		r.Get("/verifications/{id}", handlers.NewVerificationHandler(verificationSvc).GetByID)

		// Phase 1 — AML
		r.Post("/aml/checks", handlers.NewAMLHandler(amlSvc).RunCheck)

		// Phase 1 — KYB
		r.Post("/kyb/checks", handlers.NewKYBHandler(kybSvc).RunCheck)

		// Phase 1 — Policies
		r.Post("/policies", handlers.NewPolicyHandler(policySvc).Create)
		r.Get("/policies", handlers.NewPolicyHandler(policySvc).List)
		r.Delete("/policies/{id}", handlers.NewPolicyHandler(policySvc).Delete)
		r.Post("/policies/evaluate", handlers.NewPolicyHandler(policySvc).Evaluate)

		// Phase 1 — Wallets
		r.Post("/wallets", handlers.NewWalletHandler(walletSvc).Link)
		r.Get("/wallets/{address}", handlers.NewWalletHandler(walletSvc).GetByAddress)

		// Phase 1 — Risk
		r.Post("/risk/score", handlers.RiskScore)

		// Phase 1 — Metering
		r.Get("/usage", handlers.NewMeteringHandler(meteringSvc).GetSummary)

		// Phase 2 — Identity Profiles
		r.Post("/profiles", handlers.NewIdentityProfileHandler(profileSvc).Create)
		r.Get("/profiles/{external_id}", handlers.NewIdentityProfileHandler(profileSvc).Get)
		r.Patch("/profiles/{external_id}", handlers.NewIdentityProfileHandler(profileSvc).Update)

		// Phase 2 — Workflows
		r.Post("/workflows", handlers.NewWorkflowHandler(workflowSvc).Create)
		r.Post("/workflows/execute", handlers.NewWorkflowHandler(workflowSvc).Execute)

		// Phase 2 — Multi-provider Routing
		r.Post("/routing/routes", handlers.NewRoutingHandler(routingSvc).SetRoute)
		r.Get("/routing/routes", handlers.NewRoutingHandler(routingSvc).List)
		r.Get("/routing/resolve", handlers.NewRoutingHandler(routingSvc).Resolve)

		// Phase 2 — Stellar Monitoring
		r.Post("/stellar/monitors", handlers.NewStellarHandler(stellarSvc).AddMonitor)
		r.Post("/stellar/scan/{address}", handlers.NewStellarHandler(stellarSvc).Scan)
		r.Get("/stellar/flagged/{address}", handlers.NewStellarHandler(stellarSvc).GetFlagged)

		// Audit
		r.Get("/audit-events", handlers.NewAuditHandler(auditLogger).List)
	})

	return r
}
