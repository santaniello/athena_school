package desktop

import (
	"context"
	"errors"
	"testing"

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
