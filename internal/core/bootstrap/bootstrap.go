package bootstrap

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/noirrs/fortis-one-backend/internal/core/authstate"
	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	"github.com/noirrs/fortis-one-backend/internal/core/cloudflare"
	"github.com/noirrs/fortis-one-backend/internal/core/config"
	"github.com/noirrs/fortis-one-backend/internal/core/geoip"
	"github.com/noirrs/fortis-one-backend/internal/core/knock"
	"github.com/noirrs/fortis-one-backend/internal/core/llm"
	"github.com/noirrs/fortis-one-backend/internal/core/mongodb"
	redisclient "github.com/noirrs/fortis-one-backend/internal/core/redis"
	scheduler "github.com/noirrs/fortis-one-backend/internal/core/scheduler"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/argon2id"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/keys"
	jwtpkg "github.com/noirrs/fortis-one-backend/internal/core/security/jwt"
	"github.com/noirrs/fortis-one-backend/internal/core/security/matrix"
	"github.com/noirrs/fortis-one-backend/internal/core/server"
	"github.com/noirrs/fortis-one-backend/internal/core/telegram"
	academia "github.com/noirrs/fortis-one-backend/internal/modules/academia"
	academiahandlers "github.com/noirrs/fortis-one-backend/internal/modules/academia/handlers"
	athletic "github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	athletichandlers "github.com/noirrs/fortis-one-backend/internal/modules/athletic/handlers"
	authmod "github.com/noirrs/fortis-one-backend/internal/modules/auth"
	authhandlers "github.com/noirrs/fortis-one-backend/internal/modules/auth/handlers"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	contacts "github.com/noirrs/fortis-one-backend/internal/modules/contacts"
	contactshandlers "github.com/noirrs/fortis-one-backend/internal/modules/contacts/handlers"
	dashboard "github.com/noirrs/fortis-one-backend/internal/modules/dashboard"
	dashboardhandlers "github.com/noirrs/fortis-one-backend/internal/modules/dashboard/handlers"
	goals "github.com/noirrs/fortis-one-backend/internal/modules/goals"
	goalshandlers "github.com/noirrs/fortis-one-backend/internal/modules/goals/handlers"
	lms "github.com/noirrs/fortis-one-backend/internal/modules/lms"
	lmshandlers "github.com/noirrs/fortis-one-backend/internal/modules/lms/handlers"
	logistics "github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	logisticshandlers "github.com/noirrs/fortis-one-backend/internal/modules/logistics/handlers"
	macros "github.com/noirrs/fortis-one-backend/internal/modules/macros"
	macroshandlers "github.com/noirrs/fortis-one-backend/internal/modules/macros/handlers"
	"github.com/noirrs/fortis-one-backend/internal/modules/passcode"
	setupmod "github.com/noirrs/fortis-one-backend/internal/modules/setup"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	fortisErrors "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
	modes "github.com/noirrs/fortis-one-backend/internal/shared/types/system"
)

func Boot() {
	// 1. Load config
	cfg := config.LoadConfig()

	// 2. Connect MongoDB
	mongoDB, err := mongodb.NewMongoDB(cfg)
	if err != nil {
		panic("MongoDB connection failed: " + err.Error())
	}
	database := mongoDB.GetDatabase()

	// 3. Connect Redis
	redis, err := redisclient.NewClient(cfg.Redis)
	if err != nil {
		panic("Redis connection failed: " + err.Error())
	}
	defer redis.Close()

	// 4. Connect Vault
	vaultClient, err := keys.NewVaultClient(
		cfg.Security.KeyManagement.VaultAddress,
		cfg.Security.KeyManagement.VaultToken,
	)
	if err != nil {
		panic("Vault connection failed: " + err.Error())
	}

	// 5. Fetch KV secrets
	ctx := context.Background()
	pepperBytes, err := vaultClient.GetKVSecret(ctx, "fortis/passcode-pepper")
	if err != nil {
		panic("Vault KV: passcode-pepper not found: " + err.Error())
	}
	jwtKeyBytes, err := vaultClient.GetKVSecret(ctx, "fortis/jwt-key")
	if err != nil {
		panic("Vault KV: jwt-key not found: " + err.Error())
	}
	knockKeyBytes, err := vaultClient.GetKVSecret(ctx, "fortis/knock-key")
	if err != nil {
		panic("Vault KV: knock-key not found: " + err.Error())
	}
	// LMS token is OPTIONAL: absent -> the integration is disabled and the
	// app still boots (same spirit as empty Cloudflare/Telegram tokens). By this
	// point Vault is proven reachable (the fetches above would have panicked), so
	// an error here means the secret simply is not set.
	lmsTokenBytes, lmsErr := vaultClient.GetKVSecret(ctx, "fortis/lms-token")
	lmsEnabled := lmsErr == nil && len(lmsTokenBytes) > 0

	// 6. Init log KeyManager (transit engine)
	logsKeyManager, err := keys.NewKeyManager(vaultClient, cfg.Security.KeyManagement.KeyTTL, "log-master")
	if err != nil {
		panic("KeyManager init failed: " + err.Error())
	}

	// 7. Init SinkManager and Logger
	sinkManager, err := logging.NewSinkManager(logging.SinkConfig{
		Collection:     "logs",
		EnableTerminal: true,
	}, *database, logsKeyManager)
	if err != nil {
		panic("SinkManager init failed: " + err.Error())
	}

	logger := logging.New(sinkManager, types.Debug, logsKeyManager, logging.Context{
		Component: "bootstrap",
		Mode:      modes.ModeNormal,
		TraceID:   "init-0001",
	})
	moduleLogger := logging.New(sinkManager, types.Info, logsKeyManager, logging.Context{
		Component: "modules",
		Mode:      modes.ModeNormal,
		TraceID:   "module-0001",
	})

	logger.Log(types.Info, types.MsgBootStart, nil)

	// 8. Init GeoIP resolver
	geoResolver, err := geoip.NewResolver(cfg.GeoIP.DBPath)
	if err != nil {
		logger.WithField("error", err.Error()).Error(types.MsgBootError)
		panic("GeoIP init failed: " + err.Error())
	}
	defer geoResolver.Close()

	// 9. Init Cloudflare WAF client
	wafClient := cloudflare.NewWAFClient(
		cfg.Cloudflare.APIToken,
		cfg.Cloudflare.ZoneID,
		cfg.Cloudflare.WAFRuleID,
		logger,
	)

	// 10. Init Telegram bot
	telegramBot := telegram.NewBot(cfg.Telegram.BotToken, cfg.Telegram.ChatID, logger)

	// 11. Init auth state store
	authStateStore := authstate.NewStore(redis.Unwrap())

	// 12. Init knock verifier (with Redis-backed replay protection)
	knockKeyRaw, err := base64.StdEncoding.DecodeString(string(knockKeyBytes))
	if err != nil {
		panic("knock-key in Vault is not valid base64: " + err.Error())
	}
	nonceStore := knock.NewRedisNonceStore(redis.Unwrap())
	knockVerifier := knock.NewVerifier(knockKeyRaw, cfg.Knock.SignatureWindowSecs, nonceStore)

	// 13. Init JWT signer
	jwtTTL := time.Duration(cfg.Security.JWTConfig.AccessTokenExpiresIn) * time.Second
	refreshTTL := time.Duration(cfg.Security.JWTConfig.RefreshTokenExpiresIn) * time.Second
	jwtSigner := jwtpkg.NewSigner(jwtKeyBytes, cfg.Security.JWTConfig.Issuer, jwtTTL, refreshTTL)

	// 14. Init repositories
	passcodeRepo := passcode.NewPasscodeRepository(database, moduleLogger)
	sessionRepo := authmod.NewSessionRepository(database, moduleLogger)
	macroRepo := macros.NewMacroRepository(database, moduleLogger)
	goTemplateRepo := logistics.NewTemplateRepository(database, moduleLogger)
	goMissionRepo := logistics.NewMissionRepository(database, moduleLogger)
	documentRepo := logistics.NewDocumentRepository(database, moduleLogger)
	milestoneRepo := logistics.NewMilestoneRepository(database, moduleLogger)
	sideQuestRepo := logistics.NewSideQuestRepository(database, moduleLogger)
	courseRepo := academia.NewCourseRepository(database, moduleLogger)
	assessmentRepo := academia.NewAssessmentRepository(database, moduleLogger)
	studyBlockRepo := academia.NewStudyBlockRepository(database, moduleLogger)
	studySessionRepo := academia.NewStudySessionRepository(database, moduleLogger)
	athProgramRepo := athletic.NewProgramRepository(database, moduleLogger)
	athInstanceRepo := athletic.NewInstanceRepository(database, moduleLogger)
	athPRRepo := athletic.NewPRRepository(database, moduleLogger)
	athInjuryRepo := athletic.NewInjuryRepository(database, moduleLogger)
	goalRepo := goals.NewGoalRepository(database, moduleLogger)
	habitRepo := goals.NewHabitRepository(database, moduleLogger)
	habitInstanceRepo := goals.NewHabitInstanceRepository(database, moduleLogger)

	// 15. Init services
	argon2Cfg := argon2id.Config{
		Memory:      cfg.Security.Argon2ID.Memory,
		Iterations:  cfg.Security.Argon2ID.Iterations,
		Parallelism: cfg.Security.Argon2ID.Parallelism,
		KeyLen:      cfg.Security.Argon2ID.KeyLen,
		SaltLen:     cfg.Security.Argon2ID.SaltLen,
	}
	gridStore := matrix.NewRedisGridStore(redis.Unwrap())
	sessionService := authmod.NewSessionService(sessionRepo, moduleLogger)
	passcodeService := passcode.NewPasscodeService(
		passcodeRepo, validator.New(), moduleLogger, argon2Cfg, gridStore, pepperBytes, sessionService,
	)
	sessionService.SetPasscodeLookup(passcodeService)
	baseLoc, err := time.LoadLocation(cfg.Scheduler.BaseTimezone)
	if err != nil {
		panic("invalid SCHEDULER_BASE_TIMEZONE: " + err.Error())
	}
	macroService := macros.NewMacroService(macroRepo, baseLoc, moduleLogger)
	groundOpsService := logistics.NewGroundOpsService(goTemplateRepo, goMissionRepo, cfg.Tasks.HorizonDays, baseLoc, moduleLogger)
	documentService := logistics.NewDocumentService(documentRepo, goMissionRepo, baseLoc, moduleLogger)
	milestoneService := logistics.NewMilestoneService(milestoneRepo, goMissionRepo, moduleLogger)
	sideQuestService := logistics.NewSideQuestService(sideQuestRepo, moduleLogger)
	// goMissionRepo (logistics.MissionRepository) structurally satisfies academia.PrepStore.
	assessmentService := academia.NewAssessmentService(assessmentRepo, goMissionRepo, moduleLogger)
	courseService := academia.NewCourseService(courseRepo, assessmentRepo, goMissionRepo, moduleLogger)
	studyService := academia.NewStudyService(studyBlockRepo, studySessionRepo, baseLoc, moduleLogger)
	academiaDashboard := academia.NewDashboardService(courseService, assessmentRepo, studySessionRepo, baseLoc, moduleLogger)
	goalService := goals.NewGoalService(goalRepo, moduleLogger)
	habitService := goals.NewHabitService(habitRepo, habitInstanceRepo, baseLoc, moduleLogger)
	trainingService := athletic.NewTrainingService(athProgramRepo, athInstanceRepo, baseLoc, moduleLogger)
	prService := athletic.NewPRService(athPRRepo, moduleLogger)
	injuryService := athletic.NewInjuryService(athInjuryRepo, moduleLogger)
	// Discipline reads Macros via a narrow adapter over the macro repo (no import cycle).
	disciplineService := athletic.NewDisciplineService(athInstanceRepo, athletic.NewMacroAdapter(macroRepo), baseLoc, moduleLogger)

	// LMS (Canvas) integration — optional. Wired only when the Vault token is
	// present; otherwise no client, no routes, no job, and the app boots normally.
	var lmsSyncService *lms.SyncService
	var lmsHandler *lmshandlers.Handler
	if lmsEnabled {
		canvasClient := canvas.New(cfg.LMS.BaseURL, string(lmsTokenBytes))
		lmsLinkRepo := lms.NewLinkRepository(database, moduleLogger)
		lmsSink := lmsAcademiaSink{courses: courseService, assessments: assessmentService}
		lmsDiscovery := lms.NewDiscoveryService(canvasClient, lmsLinkRepo, moduleLogger)
		lmsSyncService = lms.NewSyncService(canvasClient, lmsLinkRepo, lmsSink, cfg.LMS.BaseURL, baseLoc, moduleLogger)
		lmsHandler = &lmshandlers.Handler{
			Discovery: lmsDiscovery,
			Sync:      lmsSyncService,
			Sessions:  sessionService,
			Passcodes: passcodeService,
			Logger:    moduleLogger,
		}
	} else {
		logger.Log(types.Info, types.MsgLMSDisabled, nil)
	}

	// 16. Init handlers
	authHandler := &authhandlers.Handler{
		PasscodeService: passcodeService,
		SessionService:  sessionService,
		WAF:             wafClient,
		Telegram:        telegramBot,
		AuthState:       authStateStore,
		KnockVerifier:   knockVerifier,
		JWTSigner:       jwtSigner,
		GeoIP:           geoResolver,
		Logger:          moduleLogger,
	}
	setupHandler := &setupmod.Handler{
		PasscodeService:   passcodeService,
		WAF:               wafClient,
		CancelSetupWindow: func() {}, // replaced below if first-boot
		Logger:            moduleLogger,
	}
	// Macros natural-language parse — optional. Built only when an LLM key is
	// configured; otherwise Parser stays nil and /parse returns 503.
	var macroParser *macros.ParseService
	if cfg.LLM.APIKey != "" {
		gen, llmErr := llm.New(cfg.LLM.Provider, cfg.LLM.APIKey, cfg.LLM.Model)
		if llmErr != nil {
			logger.WithField("error", llmErr.Error()).Error(types.MsgMacroParseDisabled)
		} else {
			macroParser = macros.NewParseService(gen, macroService, moduleLogger)
		}
	} else {
		logger.Log(types.Info, types.MsgMacroParseDisabled, nil)
	}
	macroHandler := &macroshandlers.Handler{
		Service: macroService,
		Logger:  moduleLogger,
	}
	// Set Parser only when non-nil: assigning a nil *ParseService to the
	// interface field would make it a non-nil typed-nil and defeat the handler's
	// `Parser == nil` 503 guard.
	if macroParser != nil {
		macroHandler.Parser = macroParser
	}
	logisticsHandler := &logisticshandlers.Handler{
		Service:    groundOpsService,
		Documents:  documentService,
		SideQuests: sideQuestService,
		Milestones: milestoneService,
		Logger:     moduleLogger,
	}
	academiaHandler := &academiahandlers.Handler{
		Courses:     courseService,
		Assessments: assessmentService,
		Study:       studyService,
		Dashboard:   academiaDashboard,
		Logger:      moduleLogger,
	}
	athleticHandler := &athletichandlers.Handler{
		Training:   trainingService,
		PRs:        prService,
		Injuries:   injuryService,
		Discipline: disciplineService,
		Logger:     moduleLogger,
	}

	// 17. Create server and register routes
	srv := server.New(cfg.Server, cfg.CORS.AllowedOrigins)
	app := srv.App()

	// requireSession is the session-auth middleware shared by every
	// authenticated domain module. It is built once here — rather than inside
	// each module's RegisterRoutes — so domain handlers no longer carry the JWT
	// signer or auth service; only bootstrap wires auth into their chains. The
	// auth module builds its own (it also needs the session service for its
	// access-level checks), and setup is unauthenticated.
	requireSession := authmw.RequireSession(jwtSigner, sessionService)

	authhandlers.RegisterRoutes(app.Group("/api/v1/auth"), authHandler, cfg.RateLimit.RequestsPerMinuteGlobal)
	setupmod.RegisterRoutes(app.Group("/api/v1/setup"), setupHandler, cfg.RateLimit.RequestsPerMinuteGlobal)
	macroshandlers.RegisterRoutes(app.Group("/api/v1/macros"), macroHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
	logisticshandlers.RegisterRoutes(app.Group("/api/v1/logistics"), logisticsHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
	academiahandlers.RegisterRoutes(app.Group("/api/v1/academia"), academiaHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
	athletichandlers.RegisterRoutes(app.Group("/api/v1/athletic"), athleticHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
	if lmsHandler != nil {
		lmshandlers.RegisterRoutes(app.Group("/api/v1/lms"), lmsHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
	}

	contactRepo := contacts.NewContactRepository(database, moduleLogger)
	contactService := contacts.NewContactService(contactRepo, moduleLogger)
	contactHandler := &contactshandlers.Handler{
		Service: contactService,
		Logger:  moduleLogger,
	}
	contactshandlers.RegisterRoutes(app.Group("/api/v1/contacts"), contactHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)

	// Cross-module read-only fan-out: unified calendar over every schedulable
	// collection (GroundOps missions, training instances, study sessions).
	calendarService := dashboard.NewCalendarService(
		[]string{"mission", "training", "study", "class"}, moduleLogger,
		goMissionRepo, athInstanceRepo, studySessionRepo,
		dashboard.NewCourseMeetingReader(courseMeetingSource{courseRepo}),
	)
	// Derived cross-module alerts (read-only; no storage): overdue missions,
	// expiring documents, upcoming exams, active injuries — via thin adapters
	// over the module repos (see dashboard_adapters.go).
	alertService := dashboard.NewAlertService(
		missionAlertSource{goMissionRepo}, docAlertSource{documentRepo},
		examAlertSource{assessmentRepo}, injuryAlertSource{athInjuryRepo},
		baseLoc, moduleLogger,
	)
	dashboardHandler := &dashboardhandlers.Handler{Calendar: calendarService, Alerts: alertService, Logger: moduleLogger}
	dashboardhandlers.RegisterRoutes(app.Group("/api/v1"), dashboardHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)

	goalsHandler := &goalshandlers.Handler{Goals: goalService, Habits: habitService, Logger: moduleLogger}
	goalshandlers.RegisterRoutes(app.Group("/api/v1"), goalsHandler, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)

	// 18. First-boot WAF check
	if _, err := passcodeService.GetRootPasscode(ctx); err == fortisErrors.ErrNotFound {
		if cfErr := wafClient.OpenSetupWindow(ctx); cfErr != nil {
			logger.WithField("error", cfErr.Error()).Error(types.MsgBootError)
		}
		setupCtx, cancelSetup := context.WithTimeout(context.Background(), 5*time.Minute)
		setupHandler.CancelSetupWindow = cancelSetup
		go func() {
			<-setupCtx.Done()
			if setupCtx.Err() == context.DeadlineExceeded {
				logger.Warn(types.MsgSecuritySetupTimerExpired, nil)
				_ = wafClient.CloseWindow(context.Background())
			}
		}()
	}

	logger.Log(types.Info, types.MsgBootComplete, nil)

	// 19. Start nightly materialization scheduler
	runner := scheduler.NewRunner(scheduler.SystemClock(), baseLoc, cfg.Scheduler.MaterializationHour, moduleLogger)
	runner.Register(logistics.NewMaterializeJob(groundOpsService))
	runner.Register(athletic.NewMaterializeJob(trainingService))
	runner.Register(academia.NewStudyMaterializeJob(studyService))
	runner.Register(goals.NewHabitMaterializeJob(habitService))
	runOnceCtx, cancelRunOnce := context.WithTimeout(context.Background(), 30*time.Second)
	runner.RunOnce(runOnceCtx) // catch up on boot (local materialization only — fast)
	cancelRunOnce()
	// Register the network-heavy LMS sync AFTER the boot catch-up so it never
	// runs under the 30s boot budget (≈6 Canvas calls per course would routinely
	// deadline there); the nightly Start, which has no deadline, picks it up.
	if lmsSyncService != nil {
		runner.Register(lms.NewSyncJob(lmsSyncService))
	}
	go runner.Start(context.Background()) // nightly thereafter

	// 20. Start server
	addr := fmt.Sprintf("%s:%s", cfg.Server.Host, cfg.Server.Port)
	if err := srv.Listen(addr); err != nil {
		logger.WithField("error", err.Error()).Error(types.MsgServiceError)
		panic("Server failed: " + err.Error())
	}
}
