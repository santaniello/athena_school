// Package main is the desktop entry point for the Athena application.
package main

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	goruntime "runtime"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	applicationarchitecture "github.com/santaniello/athena/internal/application/architecture"
	applicationbackup "github.com/santaniello/athena/internal/application/backup"
	applicationexercise "github.com/santaniello/athena/internal/application/exercise"
	"github.com/santaniello/athena/internal/application/folder"
	applicationingest "github.com/santaniello/athena/internal/application/ingest"
	applicationknowledge "github.com/santaniello/athena/internal/application/knowledge"
	applicationmindmap "github.com/santaniello/athena/internal/application/mindmap"
	"github.com/santaniello/athena/internal/application/modelcatalog"
	"github.com/santaniello/athena/internal/application/onboarding"
	"github.com/santaniello/athena/internal/application/opgate"
	"github.com/santaniello/athena/internal/application/oplog"
	applicationprogress "github.com/santaniello/athena/internal/application/progress"
	applicationquiz "github.com/santaniello/athena/internal/application/quiz"
	applicationreset "github.com/santaniello/athena/internal/application/reset"
	"github.com/santaniello/athena/internal/application/settings"
	"github.com/santaniello/athena/internal/application/study"
	applicationstudyplan "github.com/santaniello/athena/internal/application/studyplan"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	"github.com/santaniello/athena/internal/infrastructure/athenahome"
	"github.com/santaniello/athena/internal/infrastructure/backupfile"
	"github.com/santaniello/athena/internal/infrastructure/configfile"
	"github.com/santaniello/athena/internal/infrastructure/exercisesource"
	"github.com/santaniello/athena/internal/infrastructure/googledrive"
	"github.com/santaniello/athena/internal/infrastructure/keychain"
	"github.com/santaniello/athena/internal/infrastructure/mindmapsource"
	"github.com/santaniello/athena/internal/infrastructure/openrouter"
	"github.com/santaniello/athena/internal/infrastructure/profilefile"
	"github.com/santaniello/athena/internal/infrastructure/progresssource"
	"github.com/santaniello/athena/internal/infrastructure/quizsource"
	"github.com/santaniello/athena/internal/infrastructure/sqlite"
	"github.com/santaniello/athena/internal/infrastructure/studyoffers"
	"github.com/santaniello/athena/internal/infrastructure/vectorstore"
	"github.com/santaniello/athena/internal/infrastructure/webfetch"
	"github.com/santaniello/athena/internal/interfaces/desktop"
)

// frontend/ must stay inside this module (no nested go.mod) for this
// directive to work — go:embed cannot reach into a different Go module.
// That's why the node_modules-vs-Go-tooling firewall lives one level
// deeper, at frontend/node_modules/go.mod, instead of here.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	logsDir, err := athenahome.File("logs")
	if err != nil {
		failBeforeLogger("resolving logs directory", err)
	}
	configPath, err := athenahome.File("config.yaml")
	if err != nil {
		failBeforeLogger("resolving config path", err)
	}
	configStore := configfile.NewStore(configPath)
	cfg, cfgErr := configStore.Load()
	effectiveLogging := cfg.Logging.Effective()

	lifecycle := newAppLifecycle(logsDir, effectiveLogging)
	defer lifecycle.Shutdown()
	appLog := lifecycle.log
	appLog.Info("Athena starting", "version", buildVersion())
	logConfigLoaded(appLog, effectiveLogging, cfgErr)

	dbPath, err := athenahome.File("athena.db")
	if err != nil {
		lifecycle.Fatal("resolving database path", err)
	}
	profilePath, err := athenahome.File("profile.json")
	if err != nil {
		lifecycle.Fatal("resolving profile path", err)
	}
	retrievalThresholds, thresholdsErr := domainknowledge.NewRetrievalThresholds(
		domainknowledge.DefaultMinSimilarity, domainknowledge.DefaultSufficiency,
	)
	if thresholdsErr != nil {
		lifecycle.Fatal("configuring retrieval thresholds", thresholdsErr)
	}
	storageLog := lifecycle.module("storage")
	db, err := sqlite.Open(dbPath, sqlite.WithOpenLogger(storageLog))
	if err != nil {
		lifecycle.Fatal("opening database", err)
	}
	// Closed by the lifecycle before the log file, so a close error is logged
	// whether shutdown comes from Wails OnShutdown, the defer or a fatal exit.
	lifecycle.CloseOnShutdown(func() {
		storageLog.Info("closing database", sqlite.PoolStats(db)...)
		if err := db.Close(); err != nil {
			storageLog.Error("closing database failed", "error", err)
		}
	})

	watchdog := oplog.NewWatchdog(
		time.Duration(effectiveLogging.SlowOperationSeconds)*time.Second,
		func() []any { return sqlite.PoolStats(db) },
	)
	tracerOf := func(module string, options ...oplog.TracerOption) *oplog.Tracer {
		return watchdog.Tracer(lifecycle.module(module), options...)
	}
	archLabTracer := tracerOf("arch-lab", oplog.ExpectErrors(desktop.ExpectedExerciseError))
	quizTracer := tracerOf("quiz", oplog.ExpectErrors(desktop.ExpectedQuizError))
	mindMapTracer := tracerOf("mind-map", oplog.ExpectErrors(desktop.ExpectedMindMapError))
	appTracer := tracerOf("application")

	profiles := profilefile.NewStore(profilePath)
	keyValidator := openrouter.NewValidator("")
	onboardingService := onboarding.NewService(profiles, configStore, keyValidator)

	usageRepo := sqlite.NewUsageRepository(db)
	// One resolver feeds the LLM client, the ingest service, the vector index
	// loader and the summary window; the Settings screen updates it, so a
	// model change applies to the next call without a restart.
	modelResolver := domainllm.NewOverridableResolver()
	llmClient := openrouter.NewClient("", cfg.OpenRouterKey, usageRepo,
		openrouter.WithModelResolver(modelResolver), openrouter.WithLogger(lifecycle.module("openrouter")))
	settingsService := settings.NewService(configStore, llmClient, modelResolver)
	if err := settingsService.ApplyStored(); err != nil {
		appLog.Warn("applying stored model settings failed", "error", err)
	}
	studySessions := sqlite.NewSessionRepository(db)
	studyMessages := sqlite.NewMessageRepository(db)
	folders := sqlite.NewFolderRepository(db)
	knowledgeItems := sqlite.NewKnowledgeRepository(db)
	knowledgeChunks := sqlite.NewChunkRepository(db)
	messageSources := sqlite.NewMessageSourceRepository(db)
	transactor := sqlite.NewSQLTransactor(db, sqlite.WithPoolHealth(storageLog,
		time.Duration(effectiveLogging.DBWaitWarnSeconds)*time.Second,
		time.Duration(effectiveLogging.DBWaitTimeoutSeconds)*time.Second))
	vectorStore := vectorstore.New()
	knowledgeLog := lifecycle.module("application")
	indexLoader := applicationknowledge.NewIndexLoader(knowledgeChunks, vectorStore, modelResolver,
		applicationknowledge.WithIndexLoaderLogger(knowledgeLog))
	knowledgeService := applicationknowledge.NewService(knowledgeItems, llmClient, knowledgeChunks, transactor, vectorStore, indexLoader, retrievalThresholds,
		applicationknowledge.WithLogger(knowledgeLog))
	queryEnricher := applicationknowledge.NewHydeEnricher(llmClient)
	catalogService := modelcatalog.NewService(llmClient)
	contextResolver := newContextResolver(catalogService, appLog)
	summaryWindow := study.NewSummaryWindow(modelResolver, contextResolver)
	challengeRepo := sqlite.NewChallengeRepository(db)
	rubricRepo := sqlite.NewRubricRepository(db)
	problemRepo := sqlite.NewCanonicalProblemRepository(db)
	sessionTopics := exercisesource.NewSessionTopics(studySessions, folders)
	generationService := applicationexercise.NewGenerationService(
		sessionTopics,
		exercisesource.NewSummaries(sqlite.NewConversationSummaryRepository(db)),
		exercisesource.NewProfiles(profiles),
		exercisesource.NewNotes(knowledgeService),
		challengeRepo,
		llmClient,
		applicationarchitecture.StarterDiagramRenderer{},
		applicationexercise.NewChallengeService(challengeRepo, sessionTopics, problemRepo),
		applicationexercise.NewRubricService(challengeRepo, rubricRepo),
		transactor,
		problemRepo,
	)

	offerService := applicationexercise.NewOfferService(
		sqlite.NewOfferRepository(db), challengeRepo, sqlite.NewSessionExerciseRepository(db),
		generationService, exercisesource.NewProfiles(profiles), sessionTopics, transactor,
	)

	feedbackService := applicationexercise.NewFeedbackService(
		sqlite.NewSessionExerciseRepository(db), challengeRepo, rubricRepo, sqlite.NewAttemptRepository(db),
		sqlite.NewEvaluationRepository(db),
	)

	sessionExerciseService := applicationexercise.NewSessionExerciseService(
		sqlite.NewSessionExerciseRepository(db), challengeRepo, sqlite.NewAttemptRecordRepository(db),
	)

	quizRepo := sqlite.NewQuizRepository(db)
	quizGenerationService := applicationquiz.NewGenerationService(
		quizsource.NewSessions(studySessions),
		quizsource.NewSummaries(sqlite.NewConversationSummaryRepository(db)),
		quizsource.NewProfiles(profiles),
		quizsource.NewNotes(knowledgeService),
		llmClient,
		quizRepo,
	)
	quizService := applicationquiz.NewService(quizRepo)
	quizOfferService := applicationquiz.NewOfferService(sqlite.NewQuizOfferRepository(db), quizRepo, quizGenerationService)

	mindMapRepo := sqlite.NewMindMapRepository(db)
	mindMapGenerationService := applicationmindmap.NewGenerationService(
		mindmapsource.NewSessions(studySessions),
		mindmapsource.NewSummaries(sqlite.NewConversationSummaryRepository(db)),
		mindmapsource.NewProfiles(profiles),
		mindmapsource.NewNotes(knowledgeService),
		llmClient,
		mindMapRepo,
	)
	mindMapService := applicationmindmap.NewService(mindMapRepo)
	mindMapOfferService := applicationmindmap.NewOfferService(sqlite.NewMindMapOfferRepository(db), mindMapRepo, mindMapGenerationService)

	studyService := study.NewService(
		studySessions, studyMessages, llmClient, profiles, folders, knowledgeService, transactor, contextResolver,
		messageSources, knowledgeService, queryEnricher,
		study.WithLogger(lifecycle.module("study-session")),
		study.WithUsageReader(usageRepo),
		study.WithSummarizer(study.NewSummarizer(llmClient, profiles, study.WithSummaryModelWindow(summaryWindow))),
		study.WithSummaryWindow(summaryWindow),
		study.WithSummaries(sqlite.NewConversationSummaryRepository(db)),
		study.WithConceptStates(sqlite.NewConceptStateRepository(db)),
		study.WithConceptEvidence(sqlite.NewEvidenceRepository(db)),
		study.WithOfferGate(studyoffers.NewGate(
			exercisesource.NewOfferGate(offerService), quizsource.NewOfferGate(quizOfferService),
			studyoffers.WithMindMapOffers(mindmapsource.NewOfferGate(mindMapOfferService)),
		)),
		study.WithExerciseFeedback(exercisesource.NewFeedbackReader(feedbackService)),
	)
	studyService.SetTracer(tracerOf("study-session", oplog.ExpectErrors(desktop.ExpectedStudyError)))
	folderService := folder.NewService(folders, studySessions, knowledgeService)

	ingestedFiles := sqlite.NewIngestedFileRepository(db)
	knowledgeDocuments := sqlite.NewDocumentRepository(db)
	ingestService := applicationingest.NewService(
		knowledgeChunks, ingestedFiles, knowledgeItems, knowledgeDocuments, llmClient, transactor, vectorStore, indexLoader,
		webfetch.New(),
		applicationingest.WithModelResolver(modelResolver),
		applicationingest.WithLogger(lifecycle.module("application")),
	)

	generationService.SetTracer(archLabTracer)
	offerService.SetTracer(archLabTracer)
	quizGenerationService.SetTracer(quizTracer)
	quizOfferService.SetTracer(quizTracer)
	mindMapGenerationService.SetTracer(mindMapTracer)
	mindMapOfferService.SetTracer(mindMapTracer)

	attemptService := applicationexercise.NewAttemptService(
		sqlite.NewChallengeRepository(db), sqlite.NewRubricRepository(db), sqlite.NewAttemptRepository(db),
		sqlite.NewSubmissionRepository(db), sqlite.NewSessionExerciseRepository(db),
		studySessions, transactor, systemClock{},
	)

	hintService := applicationexercise.NewHintService(
		challengeRepo, rubricRepo, sqlite.NewAttemptRepository(db), sqlite.NewHintRepository(db),
		applicationarchitecture.NewHintGenerator(llmClient, exercisesource.NewProfiles(profiles)),
		systemClock{},
	)

	evaluationService := applicationexercise.NewEvaluationService(
		challengeRepo, rubricRepo, sqlite.NewAttemptRepository(db), sqlite.NewSubmissionRepository(db),
		sqlite.NewEvaluationRepository(db),
		applicationarchitecture.NewDiagramEvaluator(llmClient, exercisesource.NewProfiles(profiles)),
		transactor, settingsService, systemClock{},
	)

	defenseService := applicationexercise.NewDefenseService(
		challengeRepo, rubricRepo, sqlite.NewAttemptRepository(db), sqlite.NewSubmissionRepository(db),
		sqlite.NewEvaluationRepository(db), sqlite.NewDefenseRepository(db),
		applicationarchitecture.NewDefenseQuestionGenerator(llmClient, exercisesource.NewProfiles(profiles)),
		applicationarchitecture.NewUnderstandingEvaluator(llmClient, exercisesource.NewProfiles(profiles)),
		transactor, systemClock{},
	)

	attemptService.SetTracer(archLabTracer)
	evaluationService.SetTracer(archLabTracer)
	defenseService.SetTracer(archLabTracer)

	historyService := applicationexercise.NewHistoryService(
		challengeRepo, rubricRepo, sqlite.NewAttemptRepository(db), sqlite.NewSubmissionRepository(db),
		sqlite.NewEvaluationRepository(db), sqlite.NewDefenseRepository(db), sqlite.NewHintRepository(db), problemRepo,
	)

	challengeCatalog := applicationexercise.NewCatalogService(challengeRepo, sqlite.NewAttemptRecordRepository(db), exercisesource.NewProfiles(profiles), problemRepo)
	sessionService := applicationexercise.NewSessionService(sqlite.NewSessionOptionRepository(db))

	progressService := applicationprogress.NewService(
		sqlite.NewProgressReader(db), settingsService,
		applicationprogress.WithInsights(
			sqlite.NewInsightRepository(db), applicationprogress.NewInsightGenerator(llmClient),
			progresssource.NewProfiles(profiles), systemClock{},
		),
		applicationprogress.WithLogger(lifecycle.module("progress")),
		applicationprogress.WithFolderInsights(sqlite.NewFolderInsightRepository(db), applicationprogress.NewFolderInsightGenerator(llmClient)),
	)

	learningSummaryService := study.NewLearningSummaryService(study.LearningSummaryDeps{
		Sessions:              studySessions,
		Messages:              studyMessages,
		ConversationSummaries: sqlite.NewConversationSummaryRepository(db),
		Concepts:              sqlite.NewConceptStateRepository(db),
		Evidence:              sqlite.NewEvidenceRepository(db),
		LearningSummaries:     sqlite.NewLearningSummaryRepository(db),
		Notes:                 knowledgeService,
		Profiles:              profiles,
		LLM:                   llmClient,
		Summarizer:            study.NewSummarizer(llmClient, profiles, study.WithSummaryModelWindow(summaryWindow)),
		Window:                study.NewModelWindow(modelResolver, contextResolver, domainllm.TaskLearningSummary),
	})
	learningSummaryService.SetTracer(tracerOf("learning-summary", oplog.ExpectErrors(desktop.ExpectedLearningSummaryError)))

	backupsDir, err := athenahome.File("backups")
	if err != nil {
		lifecycle.Fatal("resolving backups directory", err)
	}
	backupArchive := backupfile.NewArchive(backupsDir)
	driveAccount := googledrive.NewAccount(keychain.NewStore("google-drive"), wailsruntime.BrowserOpenURL)
	driveService := applicationbackup.NewRemoteService(driveAccount, googledrive.NewClient(driveAccount), backupArchive, configStore)

	resetter := sqlite.NewResetter(db)
	resetService := applicationreset.NewService(resetter, vectorStore, indexLoader, profiles, configStore, llmClient,
		applicationreset.WithLogger(lifecycle.module("application")), applicationreset.WithRemoteBackups(driveService))

	operationGate := opgate.New()
	backupService := applicationbackup.NewService(applicationbackup.Ports{
		Archive:     backupArchive,
		Snapshotter: sqlite.NewSnapshotter(db),
		Restorer:    sqlite.NewRestorer(db),
		Config:      configStore,
		Index:       indexLoader,
		Rebuilder:   indexLoader,
		Operations:  operationGate,
		LLM:         llmClient,
		Settings:    settingsService,
		Remote:      driveService,
	}, buildVersion(), sqlite.SchemaVersion(), applicationbackup.WithLogger(lifecycle.module("application")))

	app := desktop.NewApp(
		onboardingService, profiles, configStore, studyService, folderService, knowledgeService,
		ingestService, llmClient, indexLoader, resetService,
		desktop.WithLogger(lifecycle.module("application")),
		desktop.WithModelSettings(settingsService),
		desktop.WithBackupService(backupService),
		desktop.WithDriveService(driveService),
		desktop.WithOperationGate(operationGate),
		desktop.WithAttemptService(attemptService),
		desktop.WithGenerationService(generationService),
		desktop.WithHintService(hintService),
		desktop.WithEvaluationService(evaluationService),
		desktop.WithDefenseService(defenseService),
		desktop.WithHistoryService(historyService),
		desktop.WithOfferService(offerService),
		desktop.WithSessionExerciseService(sessionExerciseService),
		desktop.WithCatalogService(challengeCatalog),
		desktop.WithCanonicalProblemService(applicationexercise.NewCanonicalProblemService(problemRepo)),
		desktop.WithProblemDraftService(applicationexercise.NewProblemDraftService(webfetch.New(), llmClient)),
		desktop.WithSessionLister(sessionService),
		desktop.WithQuizGenerationService(quizGenerationService),
		desktop.WithQuizService(quizService),
		desktop.WithQuizOfferService(quizOfferService),
		desktop.WithMindMapGenerationService(mindMapGenerationService),
		desktop.WithMindMapService(mindMapService),
		desktop.WithMindMapOfferService(mindMapOfferService),
		desktop.WithProgressService(progressService),
		desktop.WithLearningSummaryService(learningSummaryService),
		desktop.WithStudyPlanService(applicationstudyplan.NewService(sqlite.NewStudyPlanRepository(db))),
	)

	err = wails.Run(&options.App{
		Title:            "Athena",
		Width:            1024,
		Height:           768,
		WindowStartState: options.Normal,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		// Some Linux window managers open new GTK windows minimised or
		// unfocused regardless of WindowStartState — force it visible and
		// centred every launch. Bringing it to the foreground needs a
		// separate workaround; see activateLinuxWindow.
		OnStartup: func(ctx context.Context) {
			app.Startup(ctx)
			wailsruntime.WindowUnminimise(ctx)
			wailsruntime.WindowCenter(ctx)
			if goruntime.GOOS == "linux" {
				go activateLinuxWindow(appLog)
			}
		},
		// Loading begins here, after the frontend is ready to receive the
		// "knowledge-index:status" event, rather than synchronously before
		// wails.Run — so the window can render "Loading knowledge index..."
		// immediately instead of blocking on SQLite decode/normalize first.
		OnDomReady: func(ctx context.Context) {
			appLog.Info("Athena ready")
			appTracer.Go("load_knowledge_index", func() error { app.StartKnowledgeIndex(ctx); return nil })
			appTracer.Go("warm_model_catalog", func() error { catalogService.Warm(ctx); return nil })
		},
		OnShutdown: func(context.Context) {
			lifecycle.Shutdown()
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		// OnShutdown may already have closed the log file, so stderr is the
		// record that always survives.
		appLog.Error("wails run failed", "error", err)
		fmt.Fprintf(os.Stderr, "athena: wails run failed: %v\n", err)
	}
}

// activateLinuxWindow asks the window manager to raise and focus the Athena
// window. GTK's own focus request (gtk_window_present, which backs Wails'
// WindowUnminimise/WindowCenter) gets silently downgraded to a "demands
// attention" taskbar flash by focus-stealing prevention on GNOME/Cinnamon-
// family window managers when the app was launched from a terminal rather
// than a desktop launcher — confirmed on Cinnamon/Muffin, where toggling
// always-on-top produced the same flash instead of an actual focus change.
// wmctrl's activation request carries the EWMH "pager" source indicator,
// which these window managers trust instead.
//
// Matched by the window's exact title ("Athena", set via options.App.Title),
// not by PID: an earlier PID-based version parsed `wmctrl -lp` and fed the
// resulting window ID back into a second wmctrl call, which gosec's G204
// flags on any exec.Command argument that isn't a string literal — with no
// exception for values that were validated first, since the check is purely
// syntactic. A literal title keeps every exec.Command argument constant. The
// trade-off: on a machine developing this app, a window from another
// process (e.g. an editor/IDE tab) that also has the exact title "Athena"
// would be activated instead — an unlikely collision, and not destructive
// even if it happens.
//
// OnStartup can fire before the window manager has finished mapping/
// registering the window (observed directly: under a loaded system, the
// window took ~65s to show up instead of the usual ~8s), so a single
// attempt isn't reliable — retry for a few seconds. No-op (logged) if
// wmctrl isn't installed, or if the window still isn't found once the retry
// budget runs out.
func activateLinuxWindow(appLog *slog.Logger) {
	if _, err := exec.LookPath("wmctrl"); err != nil {
		appLog.Warn("wmctrl not installed, cannot bring the window to the foreground", "error", err)
		return
	}

	for range 20 {
		if exec.Command("wmctrl", "-F", "-a", "Athena").Run() == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	appLog.Warn("could not find the Athena window via wmctrl within the retry budget")
}

// systemClock is the exercise service's Clock: the real UTC time.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }
