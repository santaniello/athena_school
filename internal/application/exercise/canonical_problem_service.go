package exercise

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
)

// CanonicalProblemService registers and deletes the canonical problems. A
// problem is immutable: there is deliberately no Update. See
// specs/phases/phase-07-improve-arch-lab/04-registered-canonical-problems.md.
type CanonicalProblemService struct {
	problems domainexercise.CanonicalProblemRepository
	now      func() time.Time
	newID    func() string
}

// NewCanonicalProblemService creates a CanonicalProblemService backed by the
// given repository.
func NewCanonicalProblemService(problems domainexercise.CanonicalProblemRepository) *CanonicalProblemService {
	return &CanonicalProblemService{
		problems: problems,
		now:      func() time.Time { return time.Now().UTC() },
		newID:    uuid.NewString,
	}
}

// RegisterCanonicalProblemInput is what the user types to register a problem.
type RegisterCanonicalProblemInput struct {
	Name    domainexercise.LocalizedName
	Summary domainexercise.LocalizedName
	Level   domainexercise.Difficulty
	Core    []string
	Scale   map[domainexercise.Difficulty]string
}

// Register assigns the id and the time, builds the problem through its
// constructor and stores it. It returns domainexercise.ErrInvalidCanonicalProblem
// when a rule breaks and domainexercise.ErrCanonicalProblemNameTaken when a
// name is already used; nothing is stored then.
func (s *CanonicalProblemService) Register(ctx context.Context, input RegisterCanonicalProblemInput) (domainexercise.CanonicalProblem, error) {
	problem, err := domainexercise.NewCanonicalProblem(s.newID(), input.Name, input.Summary, input.Level, input.Core, input.Scale, s.now())
	if err != nil {
		return domainexercise.CanonicalProblem{}, fmt.Errorf("exercise: registering canonical problem: %w", err)
	}
	if err := s.problems.Create(ctx, problem); err != nil {
		return domainexercise.CanonicalProblem{}, fmt.Errorf("exercise: storing canonical problem: %w", err)
	}
	return problem, nil
}

// DeletionImpact counts the challenges and attempts that go with the problem.
func (s *CanonicalProblemService) DeletionImpact(ctx context.Context, id string) (domainexercise.DeletionImpact, error) {
	impact, err := s.problems.DeletionImpact(ctx, id)
	if err != nil {
		return domainexercise.DeletionImpact{}, fmt.Errorf("exercise: counting what a problem deletion removes: %w", err)
	}
	return impact, nil
}

// Delete removes the problem with everything under it. It cannot be undone.
func (s *CanonicalProblemService) Delete(ctx context.Context, id string) error {
	if err := s.problems.Delete(ctx, id); err != nil {
		return fmt.Errorf("exercise: deleting canonical problem: %w", err)
	}
	return nil
}
