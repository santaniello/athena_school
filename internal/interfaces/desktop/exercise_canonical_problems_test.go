package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applicationexercise "github.com/santaniello/athena/internal/application/exercise"
	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
)

type fakeProblemManager struct {
	registered applicationexercise.RegisterCanonicalProblemInput
	registerID string
	impact     domainexercise.DeletionImpact
	deletedID  string
	err        error
	exported   []byte
	imported   []byte
	report     applicationexercise.ImportReport
}

func (f *fakeProblemManager) Export(context.Context) ([]byte, error) {
	return f.exported, f.err
}

func (f *fakeProblemManager) Import(_ context.Context, data []byte) (applicationexercise.ImportReport, error) {
	f.imported = data
	return f.report, f.err
}

func (f *fakeProblemManager) Register(_ context.Context, input applicationexercise.RegisterCanonicalProblemInput) (domainexercise.CanonicalProblem, error) {
	f.registered = input
	return domainexercise.CanonicalProblem{ID: f.registerID}, f.err
}

func (f *fakeProblemManager) DeletionImpact(_ context.Context, id string) (domainexercise.DeletionImpact, error) {
	f.deletedID = id
	return f.impact, f.err
}

func (f *fakeProblemManager) Delete(_ context.Context, id string) error {
	f.deletedID = id
	return f.err
}

func newProblemApp(manager canonicalProblemManager) *App {
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, WithCanonicalProblemService(manager))
	app.ctx = context.Background()
	return app
}

func validProblemInput() RegisterCanonicalProblemInputDTO {
	return RegisterCanonicalProblemInputDTO{
		NameEN: " URL shortener ", NamePT: "Encurtador", SummaryEN: "Short links.", SummaryPT: "Links curtos.", Level: " BEGINNER ",
		Core:          []string{"Create", "Redirect"},
		ScaleBeginner: "small", ScaleIntermediate: "medium", ScaleAdvanced: "large",
	}
}

func TestApp_RegisterCanonicalProblem_passesTheInputAndReturnsTheID(t *testing.T) {
	manager := &fakeProblemManager{registerID: "p1"}

	got, err := newProblemApp(manager).RegisterCanonicalProblem(validProblemInput())

	require.NoError(t, err)
	assert.Equal(t, CanonicalProblemRefDTO{ID: "p1"}, got)
	assert.Equal(t, applicationexercise.RegisterCanonicalProblemInput{
		Name:    domainexercise.LocalizedName{EN: " URL shortener ", PT: "Encurtador"},
		Summary: domainexercise.LocalizedName{EN: "Short links.", PT: "Links curtos."},
		Level:   domainexercise.DifficultyBeginner,
		Core:    []string{"Create", "Redirect"},
		Scale: map[domainexercise.Difficulty]string{
			domainexercise.DifficultyBeginner: "small", domainexercise.DifficultyIntermediate: "medium", domainexercise.DifficultyAdvanced: "large",
		},
	}, manager.registered)
}

func TestApp_RegisterCanonicalProblem_mapsTheErrors(t *testing.T) {
	invalid := &domainexercise.InvalidCanonicalProblemError{Field: "core", Rule: "core must have 2 to 4 lines"}
	tests := map[string]struct {
		err   error
		code  string
		field string
	}{
		"invalid problem": {invalid, exerciseCodeInvalidCanonicalProblem, "core"},
		"name taken":      {domainexercise.ErrCanonicalProblemNameTaken, exerciseCodeProblemNameTaken, "name"},
		"unknown":         {errors.New("boom"), exerciseCodeInternal, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := newProblemApp(&fakeProblemManager{err: tt.err}).RegisterCanonicalProblem(validProblemInput())

			got := codeOf(t, err)
			assert.Equal(t, tt.code, got.Code)
			assert.Equal(t, tt.field, got.Field)
		})
	}
}

func TestApp_CanonicalProblemDeletionImpact_returnsTheCounts(t *testing.T) {
	manager := &fakeProblemManager{impact: domainexercise.DeletionImpact{Challenges: 2, Attempts: 4}}

	got, err := newProblemApp(manager).CanonicalProblemDeletionImpact(" p1 ")

	require.NoError(t, err)
	assert.Equal(t, DeletionImpactDTO{Challenges: 2, Attempts: 4}, got)
	assert.Equal(t, "p1", manager.deletedID)
}

func TestApp_CanonicalProblemDeletionImpact_requiresAnIDAndMapsErrors(t *testing.T) {
	_, blank := newProblemApp(&fakeProblemManager{}).CanonicalProblemDeletionImpact("  ")
	_, missing := newProblemApp(&fakeProblemManager{err: domainexercise.ErrCanonicalProblemNotFound}).CanonicalProblemDeletionImpact("p1")

	assert.Equal(t, exerciseCodeInvalidInput, codeOf(t, blank).Code)
	assert.Equal(t, exerciseCodeProblemNotFound, codeOf(t, missing).Code)
}

func TestApp_DeleteCanonicalProblem_deletesTheProblem(t *testing.T) {
	manager := &fakeProblemManager{}

	err := newProblemApp(manager).DeleteCanonicalProblem(" p1 ")

	require.NoError(t, err)
	assert.Equal(t, "p1", manager.deletedID)
}

func TestApp_DeleteCanonicalProblem_requiresAnIDAndMapsErrors(t *testing.T) {
	blank := newProblemApp(&fakeProblemManager{}).DeleteCanonicalProblem("")
	missing := newProblemApp(&fakeProblemManager{err: domainexercise.ErrCanonicalProblemNotFound}).DeleteCanonicalProblem("p1")

	assert.Equal(t, exerciseCodeInvalidInput, codeOf(t, blank).Code)
	assert.Equal(t, exerciseCodeProblemNotFound, codeOf(t, missing).Code)
}

func TestApp_DeleteCanonicalProblem_isRefusedWhileItsChallengeIsBeingGenerated(t *testing.T) {
	// Given a generation running for the problem (the manager must not be reached)
	manager := &fakeProblemManager{}
	app := newProblemApp(manager)
	_, release, ok := app.challengeGeneration.beginFor(context.Background(), "p1")
	require.True(t, ok)

	// When deleting that problem and another one
	blocked := app.DeleteCanonicalProblem("p1")
	release()
	_, _, again := app.challengeGeneration.beginFor(context.Background(), "p2")
	require.True(t, again)
	other := app.DeleteCanonicalProblem("p1")

	// Then only the first is refused, with its own code; a generation for another problem does not block
	assert.Equal(t, exerciseCodeProblemGenerating, codeOf(t, blocked).Code)
	assert.NoError(t, other)
	assert.Equal(t, "p1", manager.deletedID)
}

type fakeProblemDrafter struct {
	name, url string
	draft     applicationexercise.ProblemDraft
	err       error
}

func (f *fakeProblemDrafter) Draft(_ context.Context, name, rawURL string) (applicationexercise.ProblemDraft, error) {
	f.name, f.url = name, rawURL
	return f.draft, f.err
}

func newDraftApp(drafter problemDrafter) *App {
	app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, WithProblemDraftService(drafter))
	app.ctx = context.Background()
	return app
}

func TestApp_DraftCanonicalProblem_mapsTheDraft(t *testing.T) {
	drafter := &fakeProblemDrafter{draft: applicationexercise.ProblemDraft{
		NameEN: "Rate limiter", Level: domainexercise.DifficultyAdvanced, Core: []string{"a", "b"}, ReferenceUnread: true,
	}}

	got, err := newDraftApp(drafter).DraftCanonicalProblem("Rate limiter", "https://x.test")

	require.NoError(t, err)
	assert.Equal(t, ProblemDraftDTO{NameEN: "Rate limiter", Level: "ADVANCED", Core: []string{"a", "b"}, ReferenceUnread: true}, got)
	assert.Equal(t, "https://x.test", drafter.url)
}

func TestApp_DraftCanonicalProblem_requiresAName(t *testing.T) {
	_, err := newDraftApp(&fakeProblemDrafter{}).DraftCanonicalProblem("  ", "")

	var exerciseErr *ExerciseError
	require.ErrorAs(t, err, &exerciseErr)
	assert.Equal(t, exerciseCodeInvalidInput, exerciseErr.Code)
}

func TestApp_DraftCanonicalProblem_refusesWhileAGenerationRuns(t *testing.T) {
	app := newDraftApp(&fakeProblemDrafter{})
	_, release, ok := app.challengeGeneration.begin(context.Background())
	require.True(t, ok)
	defer release()

	_, err := app.DraftCanonicalProblem("Rate limiter", "")

	var exerciseErr *ExerciseError
	require.ErrorAs(t, err, &exerciseErr)
	assert.Equal(t, exerciseCodeGenerationInProgress, exerciseErr.Code)
}

func TestApp_DraftCanonicalProblem_cancelledMapsToCancelled(t *testing.T) {
	_, err := newDraftApp(&fakeProblemDrafter{err: context.Canceled}).DraftCanonicalProblem("X", "")

	var exerciseErr *ExerciseError
	require.ErrorAs(t, err, &exerciseErr)
	assert.Equal(t, exerciseCodeCancelled, exerciseErr.Code)
}

func TestApp_ExportCanonicalProblems_writesTheFileTheUserChose(t *testing.T) {
	// Given a save dialog that picks a path
	manager := &fakeProblemManager{exported: []byte(`{"version":1,"problems":[]}`)}
	app := newProblemApp(manager)
	path := filepath.Join(t.TempDir(), "problems.json")
	var options wailsruntime.SaveDialogOptions
	app.saveFile = func(_ context.Context, o wailsruntime.SaveDialogOptions) (string, error) {
		options = o
		return path, nil
	}

	// When exporting
	got, err := app.ExportCanonicalProblems()

	// Then the file holds the export, owner-only, and the path is returned
	require.NoError(t, err)
	assert.Equal(t, path, got)
	assert.Equal(t, "athena-problems.json", options.DefaultFilename)
	written, err := readChosenFile(path)
	require.NoError(t, err)
	assert.Equal(t, manager.exported, written)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestApp_ExportCanonicalProblems_writesNothingWhenCancelled(t *testing.T) {
	app := newProblemApp(&fakeProblemManager{})
	app.saveFile = func(context.Context, wailsruntime.SaveDialogOptions) (string, error) { return "", nil }

	got, err := app.ExportCanonicalProblems()

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestApp_ExportCanonicalProblems_propagatesDialogAndExportFailures(t *testing.T) {
	boom := errors.New("dialog")
	failing := newProblemApp(&fakeProblemManager{})
	failing.saveFile = func(context.Context, wailsruntime.SaveDialogOptions) (string, error) { return "", boom }
	broken := newProblemApp(&fakeProblemManager{err: errors.New("disk")})
	broken.saveFile = func(context.Context, wailsruntime.SaveDialogOptions) (string, error) { return "/x", nil }

	_, dialogErr := failing.ExportCanonicalProblems()
	_, exportErr := broken.ExportCanonicalProblems()

	assert.ErrorIs(t, dialogErr, boom)
	assert.Equal(t, exerciseCodeInternal, codeOf(t, exportErr).Code)
}

func TestApp_ImportCanonicalProblems_readsTheChosenFileAndReturnsTheReport(t *testing.T) {
	// Given a file the user picks
	path := filepath.Join(t.TempDir(), "problems.json")
	require.NoError(t, os.WriteFile(path, []byte("file-content"), 0o600))
	manager := &fakeProblemManager{report: applicationexercise.ImportReport{
		Imported: 1, Skipped: 1, Invalid: 1,
		Items: []applicationexercise.ImportItem{
			{Name: "A", Status: applicationexercise.ImportStatusImported},
			{Name: "B", Status: applicationexercise.ImportStatusSkipped},
			{Name: "C", Status: applicationexercise.ImportStatusInvalid, Reason: "core needs 2 to 4 lines"},
		},
	}}
	app := newProblemApp(manager)
	app.openFile = func(context.Context, wailsruntime.OpenDialogOptions) (string, error) { return path, nil }

	// When importing
	got, err := app.ImportCanonicalProblems()

	// Then the file content reaches the use case and the report is mapped
	require.NoError(t, err)
	assert.Equal(t, []byte("file-content"), manager.imported)
	assert.Equal(t, ImportReportDTO{
		Imported: 1, Skipped: 1, Invalid: 1,
		Items: []ImportItemDTO{
			{Name: "A", Status: "imported"},
			{Name: "B", Status: "skipped"},
			{Name: "C", Status: "invalid", Reason: "core needs 2 to 4 lines"},
		},
	}, got)
}

func TestApp_ImportCanonicalProblems_doesNothingWhenCancelled(t *testing.T) {
	manager := &fakeProblemManager{}
	app := newProblemApp(manager)
	app.openFile = func(context.Context, wailsruntime.OpenDialogOptions) (string, error) { return "", nil }

	got, err := app.ImportCanonicalProblems()

	require.NoError(t, err)
	assert.True(t, got.Cancelled)
	assert.Nil(t, manager.imported)
}

func TestApp_ImportCanonicalProblems_mapsAFileItCannotUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	app := newProblemApp(&fakeProblemManager{err: applicationexercise.ErrUnsupportedExportVersion})
	app.openFile = func(context.Context, wailsruntime.OpenDialogOptions) (string, error) { return path, nil }
	invalid := newProblemApp(&fakeProblemManager{err: applicationexercise.ErrInvalidExportFile})
	invalid.openFile = app.openFile
	missing := newProblemApp(&fakeProblemManager{})
	missing.openFile = func(context.Context, wailsruntime.OpenDialogOptions) (string, error) {
		return filepath.Join(t.TempDir(), "nope.json"), nil
	}

	_, version := app.ImportCanonicalProblems()
	_, notExport := invalid.ImportCanonicalProblems()
	_, unreadable := missing.ImportCanonicalProblems()

	assert.Equal(t, exerciseCodeUnsupportedExportVersion, codeOf(t, version).Code)
	assert.Equal(t, exerciseCodeInvalidExportFile, codeOf(t, notExport).Code)
	assert.Error(t, unreadable)
}

func TestApp_ExportCanonicalProblems_replacesAnExistingFile(t *testing.T) {
	// Given an existing file at the chosen path
	app := newProblemApp(&fakeProblemManager{exported: []byte("new")})
	path := filepath.Join(t.TempDir(), "problems.json")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0o600))
	app.saveFile = func(context.Context, wailsruntime.SaveDialogOptions) (string, error) { return path, nil }

	// When exporting over it
	_, err := app.ExportCanonicalProblems()

	// Then the content is replaced, owner-only
	require.NoError(t, err)
	written, err := readChosenFile(path)
	require.NoError(t, err)
	assert.Equal(t, []byte("new"), written)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestApp_ExportCanonicalProblems_keepsThePreviousFileWhenTheWriteFails(t *testing.T) {
	// Given a destination that cannot be replaced (a non-empty directory)
	dir := t.TempDir()
	target := filepath.Join(dir, "problems.json")
	require.NoError(t, os.Mkdir(target, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(target, "keep"), []byte("x"), 0o600))
	app := newProblemApp(&fakeProblemManager{exported: []byte("new")})
	app.saveFile = func(context.Context, wailsruntime.SaveDialogOptions) (string, error) { return target, nil }

	// When exporting
	_, err := app.ExportCanonicalProblems()

	// Then it fails, the destination is untouched and no temporary file is left
	require.Error(t, err)
	assert.FileExists(t, filepath.Join(target, "keep"))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestApp_ExportCanonicalProblems_refusesAnExportTheImportCouldNotRead(t *testing.T) {
	app := newProblemApp(&fakeProblemManager{exported: make([]byte, maxTransferFileBytes+1)})
	path := filepath.Join(t.TempDir(), "problems.json")
	app.saveFile = func(context.Context, wailsruntime.SaveDialogOptions) (string, error) { return path, nil }

	_, err := app.ExportCanonicalProblems()

	assert.Equal(t, exerciseCodeExportFileTooLarge, codeOf(t, err).Code)
	assert.NoFileExists(t, path)
}

func TestApp_ImportCanonicalProblems_refusesAFileOverTheLimitInsteadOfCuttingIt(t *testing.T) {
	// Given files just at and just over the limit
	dir := t.TempDir()
	atLimit := filepath.Join(dir, "at.json")
	overLimit := filepath.Join(dir, "over.json")
	require.NoError(t, os.WriteFile(atLimit, make([]byte, maxTransferFileBytes), 0o600))
	require.NoError(t, os.WriteFile(overLimit, make([]byte, maxTransferFileBytes+1), 0o600))
	manager := &fakeProblemManager{}
	app := newProblemApp(manager)
	pick := atLimit
	app.openFile = func(context.Context, wailsruntime.OpenDialogOptions) (string, error) { return pick, nil }

	// When importing each
	_, atErr := app.ImportCanonicalProblems()
	assert.Len(t, manager.imported, maxTransferFileBytes)
	pick = overLimit
	manager.imported = nil
	_, overErr := app.ImportCanonicalProblems()

	// Then the limit itself is read whole and one byte more is refused before the use case
	require.NoError(t, atErr)
	assert.Equal(t, exerciseCodeExportFileTooLarge, codeOf(t, overErr).Code)
	assert.Nil(t, manager.imported)
}
