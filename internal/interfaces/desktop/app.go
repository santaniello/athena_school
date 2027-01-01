// Package desktop holds the Wails bindings: thin adapters exposed to the
// React frontend. They validate input, call use cases, and return results.
package desktop

import (
	"context"
	"log/slog"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	applicationexercise "github.com/santaniello/athena/internal/application/exercise"
	"github.com/santaniello/athena/internal/application/folder"
	applicationingest "github.com/santaniello/athena/internal/application/ingest"
	applicationknowledge "github.com/santaniello/athena/internal/application/knowledge"
	"github.com/santaniello/athena/internal/application/onboarding"
	"github.com/santaniello/athena/internal/application/oplog"
	applicationreset "github.com/santaniello/athena/internal/application/reset"
	"github.com/santaniello/athena/internal/application/settings"
	"github.com/santaniello/athena/internal/application/study"
	domainconfig "github.com/santaniello/athena/internal/domain/config"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	domainprofile "github.com/santaniello/athena/internal/domain/profile"
)

// App is the Wails-bound struct exposed to the frontend.
type App struct {
	ctx           context.Context
	onboarding    *onboarding.Service
	profiles      domainprofile.Store
	config        domainconfig.Store
	study         *study.Service
	folder        *folder.Service
	knowledge     *applicationknowledge.Service
	ingest        *applicationingest.Service
	index         *applicationknowledge.IndexLoader
	apiKeyUpdater domainllm.APIKeyUpdater
	reset         *applicationreset.Service
	backups       backupUseCases
	// drive is the Google Drive copy of the backups (spec 1.18).
	drive driveUseCases
	// driveLoginSlot lets one Google login run at a time, and be cancelled.
	driveLoginSlot generationSlot
	driveLoginWait time.Duration
	// operations tracks the bindings that change local data; nil tracks nothing.
	operations     operationGate
	modelSettings  *settings.Service
	exercise       *applicationexercise.AttemptService
	generator      challengeGenerator
	hints          hintGiver
	evaluations    attemptEvaluator
	defense        defenseRunner
	history        historyReader
	offers         exerciseOffers
	sessionCards   sessionExerciseCards
	catalog        challengeCatalog
	problems       canonicalProblemManager
	problemDrafter problemDrafter
	sessionLister  sessionLister
	quizGenerator  quizGenerator
	quizzes        quizUseCases
	quizOffers     quizOffers
	// progress is the Progress dashboard (spec 5.1).
	progress progressDashboard
	// studyPlans is the yearly study plan (spec 8.2).
	studyPlans studyPlanUseCases
	// quizGeneration lets one quiz generation run at a time, and be cancelled.
	quizGeneration generationSlot
	// Mind maps (spec 3.24).
	mindMapGenerator mindMapGenerator
	mindMaps         mindMapUseCases
	mindMapOffers    mindMapOffers
	// mindMapGeneration lets one mind map generation run at a time, and be cancelled.
	mindMapGeneration generationSlot
	// challengeGeneration lets one challenge generation run at a time, and be cancelled.
	challengeGeneration generationSlot
	// Learning summary of the study chat (spec 4.8).
	learningSummaries learningSummaryUseCases
	// learningSummaryGeneration lets one learning summary generation run at a
	// time, and be cancelled.
	learningSummaryGeneration generationSlot
	// emit defaults to wailsruntime.EventsEmit, which calls the standard log.Fatal (i.e.
	// os.Exit) when a.ctx was never produced by the real Wails runtime —
	// exactly the case in tests, which use context.Background(). Tests
	// override this field with a fake to observe emitted events safely.
	emit func(ctx context.Context, eventName string, data ...interface{})
	// openFile defaults to wailsruntime.OpenFileDialog, which has the same
	// real-runtime requirement as emit above. Tests override it with a
	// fake to drive PickNotesFile without a real OS dialog.
	openFile func(ctx context.Context, options wailsruntime.OpenDialogOptions) (string, error)
	// saveFile defaults to wailsruntime.SaveFileDialog, which has the same
	// real-runtime requirement as emit above. Tests override it with a
	// fake to drive DownloadExampleNote without a real OS dialog.
	saveFile func(ctx context.Context, options wailsruntime.SaveDialogOptions) (string, error)
	// reloadApp defaults to wailsruntime.WindowReloadApp, which has the
	// same real-runtime requirement as emit above. Tests override it with
	// a fake to observe that ResetLocalData triggers a reload without a
	// real Wails runtime.
	reloadApp func(ctx context.Context)
	// showWarning defaults to a native wailsruntime.MessageDialog, which has
	// the same real-runtime requirement as emit above, and returns once the
	// user closes it. Tests override it with a fake.
	showWarning func(ctx context.Context, title, message string) error
	// logger is the module-scoped logger; nil logs nothing.
	logger *slog.Logger
}

// events returns the app logger, never nil.
func (a *App) events() *slog.Logger { return oplog.Safe(a.logger) }

// NewApp creates a new App instance backed by the given onboarding
// service, profile store, config store, study service, folder service,
// knowledge service, notes-import service, the knowledge vector index
// coordinator, the live LLM client's key updater, and the local-data reset
// service.
func NewApp(
	onboardingService *onboarding.Service,
	profiles domainprofile.Store,
	config domainconfig.Store,
	studyService *study.Service,
	folderService *folder.Service,
	knowledgeService *applicationknowledge.Service,
	ingestService *applicationingest.Service,
	apiKeyUpdater domainllm.APIKeyUpdater,
	indexLoader *applicationknowledge.IndexLoader,
	resetService *applicationreset.Service,
	options ...Option,
) *App {
	app := &App{
		driveLoginWait: defaultDriveLoginWait,
		onboarding:     onboardingService,
		profiles:       profiles,
		config:         config,
		study:          studyService,
		folder:         folderService,
		knowledge:      knowledgeService,
		ingest:         ingestService,
		apiKeyUpdater:  apiKeyUpdater,
		index:          indexLoader,
		reset:          resetService,
		emit:           wailsruntime.EventsEmit,
		openFile:       wailsruntime.OpenFileDialog,
		saveFile:       wailsruntime.SaveFileDialog,
		reloadApp:      wailsruntime.WindowReloadApp,
		showWarning:    showNativeWarning,
	}
	for _, option := range options {
		option(app)
	}
	return app
}

// Startup is called by Wails once the frontend is ready. The context is
// stored so bound methods can call Wails runtime functions later, and the
// exam attempts a crash or a close left behind are discarded (spec 3.4).
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	a.discardStaleAttempts()
}
