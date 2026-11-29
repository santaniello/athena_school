package exercise

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
)

// ChallengeService implements the challenge catalog use cases. A challenge's
// content is immutable after creation, so there is deliberately no Update.
type ChallengeService struct {
	challenges domainexercise.ChallengeRepository
	sessions   SessionTopicReader
	problems   domainexercise.CanonicalProblemRepository
	now        func() time.Time
	newID      func() string
}

// NewChallengeService creates a ChallengeService backed by the given ports.
func NewChallengeService(challenges domainexercise.ChallengeRepository, sessions SessionTopicReader, problems domainexercise.CanonicalProblemRepository) *ChallengeService {
	return &ChallengeService{
		challenges: challenges,
		sessions:   sessions,
		problems:   problems,
		now:        func() time.Time { return time.Now().UTC() },
		newID:      uuid.NewString,
	}
}

// CreateChallengeInput is the content of a new challenge plus the studied
// session it comes from. The topic is not an input: it is copied from that
// session.
type CreateChallengeInput struct {
	SourceSessionID           string
	Title                     string
	Scenario                  string
	FunctionalRequirements    []string
	NonFunctionalRequirements []string
	Constraints               []string
	Objectives                []string
	Difficulty                domainexercise.Difficulty
	// Kind is INTERVIEW when empty.
	Kind   domainexercise.ChallengeKind
	Origin domainexercise.ChallengeOrigin
	// StarterDiagram is the diagram a practice starts from; empty for a blank board.
	StarterDiagram string
	// Topic and CanonicalProblemID are set only for a canonical interview,
	// which has no source session to copy the topic from. See CreateCanonical.
	Topic              string
	CanonicalProblemID string
}

// Create validates and persists a challenge. Its topic is a snapshot of the
// source session's topic, normalized, so later renaming or deleting the
// session does not change it. It returns ErrSourceSessionNotFound when the
// session does not exist, and persists nothing when the input is invalid.
func (s *ChallengeService) Create(ctx context.Context, input CreateChallengeInput) (domainexercise.Challenge, error) {
	sessionID := strings.TrimSpace(input.SourceSessionID)
	if sessionID == "" {
		return domainexercise.Challenge{}, ErrSourceSessionNotFound
	}
	session, err := s.sessions.ReadSession(ctx, sessionID)
	if err != nil {
		return domainexercise.Challenge{}, fmt.Errorf("exercise: reading source session: %w", err)
	}

	return s.store(ctx, input, domainexercise.NormalizeTopic(session.Topic), sessionID)
}

// CreateCanonical validates and persists a canonical interview: it has no
// source session, so the topic and the canonical problem id come from the
// input. It returns domainexercise.ErrCanonicalProblemNotFound when the id
// names no canonical problem (a blank one included), so no interview is stored
// that the catalog and the history cannot reach;
// domainexercise.ErrCanonicalChallengeExists when the problem already has a
// challenge of that difficulty; and persists nothing when the input is invalid.
func (s *ChallengeService) CreateCanonical(ctx context.Context, input CreateChallengeInput) (domainexercise.Challenge, error) {
	input.CanonicalProblemID = strings.TrimSpace(input.CanonicalProblemID)
	if _, err := s.problems.Find(ctx, input.CanonicalProblemID); err != nil {
		return domainexercise.Challenge{}, fmt.Errorf("exercise: invalid canonical challenge: %w", err)
	}
	input.Kind = domainexercise.ChallengeKindInterview
	return s.store(ctx, input, domainexercise.NormalizeTopic(input.Topic), "")
}

func (s *ChallengeService) store(ctx context.Context, input CreateChallengeInput, topic, sessionID string) (domainexercise.Challenge, error) {
	kind := input.Kind
	if kind == "" {
		kind = domainexercise.ChallengeKindInterview
	}
	now := s.now()
	challenge := domainexercise.Challenge{
		ID:                        s.newID(),
		Type:                      domainexercise.ChallengeTypeArchitecture,
		Kind:                      kind,
		Title:                     strings.TrimSpace(input.Title),
		Scenario:                  strings.TrimSpace(input.Scenario),
		FunctionalRequirements:    trimItems(input.FunctionalRequirements),
		NonFunctionalRequirements: trimItems(input.NonFunctionalRequirements),
		Constraints:               trimItems(input.Constraints),
		Objectives:                trimItems(input.Objectives),
		Difficulty:                input.Difficulty,
		Topic:                     topic,
		SourceSessionID:           sessionID,
		CanonicalProblemID:        input.CanonicalProblemID,
		Origin:                    input.Origin,
		TimeLimitMinutes:          domainexercise.TimeLimitFor(kind, input.Difficulty),
		DefenseQuestions:          domainexercise.DefaultDefenseQuestions,
		StarterDiagram:            input.StarterDiagram,
		CreatedAt:                 now,
		UpdatedAt:                 now,
	}
	if err := challenge.Validate(); err != nil {
		return domainexercise.Challenge{}, fmt.Errorf("exercise: invalid challenge: %w", err)
	}
	if err := s.challenges.Create(ctx, challenge); err != nil {
		return domainexercise.Challenge{}, fmt.Errorf("exercise: creating challenge: %w", err)
	}
	return challenge, nil
}

// FindCanonical returns the challenge of the canonical problem and difficulty,
// or domainexercise.ErrChallengeNotFound.
func (s *ChallengeService) FindCanonical(ctx context.Context, problemID string, difficulty domainexercise.Difficulty) (domainexercise.Challenge, error) {
	challenge, err := s.challenges.FindCanonical(ctx, problemID, difficulty)
	if err != nil {
		return domainexercise.Challenge{}, fmt.Errorf("exercise: finding canonical challenge: %w", err)
	}
	return challenge, nil
}

// Get returns the challenge with the given id, or
// domainexercise.ErrChallengeNotFound.
func (s *ChallengeService) Get(ctx context.Context, id string) (domainexercise.Challenge, error) {
	challenge, err := s.challenges.Get(ctx, id)
	if err != nil {
		return domainexercise.Challenge{}, fmt.Errorf("exercise: getting challenge: %w", err)
	}
	return challenge, nil
}

// List returns one page of the challenges matching filter.
func (s *ChallengeService) List(ctx context.Context, filter domainexercise.ChallengeFilter, page domainexercise.Page) (domainexercise.ChallengePage, error) {
	result, err := s.challenges.List(ctx, filter, page)
	if err != nil {
		return domainexercise.ChallengePage{}, fmt.Errorf("exercise: listing challenges: %w", err)
	}
	return result, nil
}

// trimItems returns a trimmed copy of items, never nil, so a challenge reads
// the same before and after a round trip through storage.
func trimItems(items []string) []string {
	trimmed := make([]string, len(items))
	for i, item := range items {
		trimmed[i] = strings.TrimSpace(item)
	}
	return trimmed
}
