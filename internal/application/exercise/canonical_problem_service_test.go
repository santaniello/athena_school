package exercise

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
	domainmocks "github.com/santaniello/athena/internal/domain/exercise/mocks"
)

func newProblemService(t *testing.T) (*CanonicalProblemService, *domainmocks.MockCanonicalProblemRepository) {
	t.Helper()
	repo := domainmocks.NewMockCanonicalProblemRepository(t)
	service := NewCanonicalProblemService(repo)
	service.now = func() time.Time { return fixedNow }
	service.newID = func() string { return "problem-1" }
	return service, repo
}

func validRegisterInput() RegisterCanonicalProblemInput {
	problem := urlShortenerProblem()
	return RegisterCanonicalProblemInput{Name: problem.Name, Summary: problem.Summary, Level: problem.Level, Core: problem.Core, Scale: problem.Scale}
}

func TestCanonicalProblemService_Register_storesTheProblemWithTheIDAndTheClock(t *testing.T) {
	// Given a valid input
	service, repo := newProblemService(t)
	ctx := context.Background()
	expected := urlShortenerProblem()
	expected.ID = "problem-1"
	expected.CreatedAt = fixedNow
	repo.EXPECT().Create(ctx, expected).Return(nil)

	// When registering it
	got, err := service.Register(ctx, validRegisterInput())

	// Then the stored problem has the assigned id and time
	require.NoError(t, err)
	assert.Equal(t, expected, got)
}

func TestCanonicalProblemService_Register_refusesAnInvalidProblemWithoutStoring(t *testing.T) {
	service, _ := newProblemService(t)
	input := validRegisterInput()
	input.Core = []string{"only one"}

	_, err := service.Register(context.Background(), input)

	assert.ErrorIs(t, err, domainexercise.ErrInvalidCanonicalProblem)
}

func TestCanonicalProblemService_Register_returnsTheRepositoryError(t *testing.T) {
	for _, failure := range []error{domainexercise.ErrCanonicalProblemNameTaken, errors.New("disk full")} {
		service, repo := newProblemService(t)
		repo.EXPECT().Create(context.Background(), urlShortenerProblemRegistered()).Return(failure)

		_, err := service.Register(context.Background(), validRegisterInput())

		assert.ErrorIs(t, err, failure)
	}
}

func urlShortenerProblemRegistered() domainexercise.CanonicalProblem {
	problem := urlShortenerProblem()
	problem.ID = "problem-1"
	problem.CreatedAt = fixedNow
	return problem
}

func TestCanonicalProblemService_DeletionImpact_returnsTheCounts(t *testing.T) {
	service, repo := newProblemService(t)
	ctx := context.Background()
	repo.EXPECT().DeletionImpact(ctx, "p1").Return(domainexercise.DeletionImpact{Challenges: 2, Attempts: 4}, nil)
	repo.EXPECT().DeletionImpact(ctx, "nope").Return(domainexercise.DeletionImpact{}, domainexercise.ErrCanonicalProblemNotFound)

	impact, err := service.DeletionImpact(ctx, "p1")
	_, missing := service.DeletionImpact(ctx, "nope")

	require.NoError(t, err)
	assert.Equal(t, domainexercise.DeletionImpact{Challenges: 2, Attempts: 4}, impact)
	assert.ErrorIs(t, missing, domainexercise.ErrCanonicalProblemNotFound)
}

func TestCanonicalProblemService_Delete_deletesTheProblemOrReturnsTheError(t *testing.T) {
	service, repo := newProblemService(t)
	ctx := context.Background()
	repo.EXPECT().Delete(ctx, "p1").Return(nil)
	repo.EXPECT().Delete(ctx, "nope").Return(domainexercise.ErrCanonicalProblemNotFound)

	assert.NoError(t, service.Delete(ctx, "p1"))
	assert.ErrorIs(t, service.Delete(ctx, "nope"), domainexercise.ErrCanonicalProblemNotFound)
}
