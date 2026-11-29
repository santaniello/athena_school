package exercise

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrChallengeNotFound is returned when no challenge matches the given ID.
var ErrChallengeNotFound = errors.New("challenge not found")

// ErrCanonicalChallengeExists is returned by ChallengeRepository.Create when a
// challenge already exists for the canonical problem and difficulty, typically
// because another generation stored it first.
var ErrCanonicalChallengeExists = errors.New("a challenge already exists for this canonical problem and difficulty")

// Listing page bounds.
const (
	DefaultPageLimit = 50
	MaxPageLimit     = 200
)

// NormalizeTopic is the form a challenge's topic snapshot is stored and
// filtered in: trimmed and lower-cased.
func NormalizeTopic(topic string) string {
	return strings.ToLower(strings.TrimSpace(topic))
}

// Page selects one slice of a listing.
type Page struct {
	Limit  int
	Offset int
}

// Normalize returns the page with Limit within (0, MaxPageLimit] and a
// non-negative Offset. A missing Limit becomes DefaultPageLimit.
func (p Page) Normalize() Page {
	if p.Limit <= 0 {
		p.Limit = DefaultPageLimit
	}
	return Page{Limit: min(p.Limit, MaxPageLimit), Offset: max(p.Offset, 0)}
}

// ChallengeFilter narrows a listing. Every non-empty field must match (AND).
type ChallengeFilter struct {
	Query      string // case-insensitive over title, scenario and topic
	Topic      string // exact, on the normalized snapshot
	Difficulty Difficulty
	Origin     ChallengeOrigin
	Kind       ChallengeKind
}

// ChallengePage is one slice of a listing plus the total matching count.
type ChallengePage struct {
	Items []Challenge
	Total int
}

// ChallengeRepository persists Challenges. Ordering of List is UpdatedAt
// descending, then ID, so pages are stable.
type ChallengeRepository interface {
	// Create returns ErrCanonicalChallengeExists when the challenge is a
	// canonical interview and one already exists for its problem and difficulty.
	Create(ctx context.Context, challenge Challenge) error
	// Get returns the challenge, or ErrChallengeNotFound.
	Get(ctx context.Context, id string) (Challenge, error)
	// FindLatestBySourceSession returns the most recently created challenge
	// whose source session is sessionID, or ErrChallengeNotFound.
	FindLatestBySourceSession(ctx context.Context, sessionID string) (Challenge, error)
	// FindCanonical returns the challenge of the canonical problem and
	// difficulty, or ErrChallengeNotFound.
	FindCanonical(ctx context.Context, problemID string, difficulty Difficulty) (Challenge, error)
	// ListCanonical returns every canonical interview, oldest first.
	ListCanonical(ctx context.Context) ([]Challenge, error)
	List(ctx context.Context, filter ChallengeFilter, page Page) (ChallengePage, error)
	// ListTitlesBySourceSession returns the titles of at most limit
	// challenges of the given kind created from sessionID, newest first. An
	// empty session id returns none.
	ListTitlesBySourceSession(ctx context.Context, sessionID string, kind ChallengeKind, limit int) ([]string, error)
	// ListTopics returns the distinct topics of the practice challenges,
	// alphabetically.
	ListTopics(ctx context.Context) ([]string, error)
}

// ErrRubricNotFound is returned when no rubric version matches, or a
// challenge has no rubric yet.
var ErrRubricNotFound = errors.New("rubric not found")

// ErrRubricVersionConflict is returned by RubricRepository.Create when the
// challenge already has a rubric with that version number, typically because
// another call stored it first. Retrying with a fresh Latest resolves it.
var ErrRubricVersionConflict = errors.New("rubric version already exists for this challenge")

// RubricRepository persists RubricVersions. A stored version is immutable, so
// there is deliberately no Update and no Delete.
type RubricRepository interface {
	// Create stores the version and its criteria atomically. It returns
	// ErrRubricVersionConflict if the challenge already has that version number.
	Create(ctx context.Context, version RubricVersion) error
	// Get returns the version, or ErrRubricNotFound.
	Get(ctx context.Context, versionID string) (RubricVersion, error)
	// Latest returns the challenge's highest version, or ErrRubricNotFound
	// if it has none.
	Latest(ctx context.Context, challengeID string) (RubricVersion, error)
	// ListVersions returns every version of the challenge's rubric, oldest
	// first. A challenge without a rubric yields an empty list.
	ListVersions(ctx context.Context, challengeID string) ([]RubricVersion, error)
}

var (
	// ErrAttemptNotFound is returned when no attempt matches, or none is in progress.
	ErrAttemptNotFound = errors.New("attempt not found")
	// ErrAnotherAttemptInProgress is returned by AttemptRepository.Create when
	// another attempt is already IN_PROGRESS.
	ErrAnotherAttemptInProgress = errors.New("another attempt is already in progress")
	// ErrInvalidSubmitTransition is returned by AttemptRepository.Submit when the
	// attempt is not in the SUBMITTED state or the submission names another attempt.
	ErrInvalidSubmitTransition = errors.New("attempt and submission do not describe a submit")
	// ErrSubmissionNotFound is returned when an attempt has no submission.
	ErrSubmissionNotFound = errors.New("submission not found")
	// ErrSessionExerciseExists is returned when a session is already linked to the challenge.
	ErrSessionExerciseExists = errors.New("session is already linked to this challenge")
	// ErrSessionExerciseNotFound is returned when a session is not linked to the challenge.
	ErrSessionExerciseNotFound = errors.New("session exercise not found")
)

// AttemptRepository persists ChallengeAttempts. Only one attempt can be
// IN_PROGRESS at a time; the store enforces it.
type AttemptRepository interface {
	// Create returns ErrAnotherAttemptInProgress if the attempt is IN_PROGRESS
	// and another one already is.
	Create(ctx context.Context, attempt ChallengeAttempt) error
	// Get returns the attempt, or ErrAttemptNotFound.
	Get(ctx context.Context, id string) (ChallengeAttempt, error)
	// Submit stores the submission and the attempt's SUBMITTED state in one
	// transaction. The attempt must already be SUBMITTED and the submission must
	// belong to it, else ErrInvalidSubmitTransition. It fails if the stored
	// attempt is not IN_PROGRESS.
	Submit(ctx context.Context, attempt ChallengeAttempt, submission Submission) error
	// ListByChallenge returns the challenge's attempts, oldest first.
	ListByChallenge(ctx context.Context, challengeID string) ([]ChallengeAttempt, error)
	// FindInProgress returns the running attempt, or ErrAttemptNotFound.
	FindInProgress(ctx context.Context) (ChallengeAttempt, error)
	// DeleteUnfinished deletes the attempt with its children unless it is
	// FINISHED, which is never touched.
	DeleteUnfinished(ctx context.Context, id string) error
	// DeleteAllUnfinished deletes every attempt that is not FINISHED and
	// returns how many it removed.
	DeleteAllUnfinished(ctx context.Context) (int, error)
	// StartEvaluation moves the attempt to EVALUATING with one conditional
	// update that only matches SUBMITTED or EVALUATION_FAILED, clearing the
	// failure reason. When no row changes, including a concurrent call that got
	// there first, it returns ErrAttemptNotEvaluable.
	StartEvaluation(ctx context.Context, id string) error
	// CompleteEvaluation moves an EVALUATING attempt to EVALUATED and stores
	// the minimum passing score frozen on it, else ErrAttemptNotEvaluating.
	CompleteEvaluation(ctx context.Context, id string, passScore int) error
	// FailEvaluation moves an EVALUATING attempt to EVALUATION_FAILED with the
	// reason, else ErrAttemptNotEvaluating.
	FailEvaluation(ctx context.Context, id, reason string) error
	// StartDefense moves an EVALUATED attempt to DEFENDING with one conditional
	// update, else ErrDefenseNotActive.
	StartDefense(ctx context.Context, id string) error
	// FinishDefense moves a DEFENDING attempt to FINISHED with one conditional
	// update, else ErrDefenseNotActive.
	FinishDefense(ctx context.Context, id string) error
	// DeleteUnfinishedEvaluations deletes every attempt left in EVALUATING or
	// EVALUATION_FAILED, with its submission and hints, and returns how many it
	// removed. Evaluated attempts are untouched.
	DeleteUnfinishedEvaluations(ctx context.Context) (int, error)
}

// ErrEvaluationNotFound is returned when an attempt has no evaluation of the kind.
var ErrEvaluationNotFound = errors.New("evaluation not found")

// EvaluationRepository persists Evaluations. A stored evaluation is final, so
// there is deliberately no Update and no Delete: it only disappears with its
// unfinished attempt.
type EvaluationRepository interface {
	// Create stores the evaluation and its criterion results atomically. An
	// attempt has at most one evaluation per kind.
	Create(ctx context.Context, evaluation Evaluation) error
	// GetByAttempt returns the attempt's evaluation of the kind, with its
	// results in rubric order, or ErrEvaluationNotFound.
	GetByAttempt(ctx context.Context, attemptID string, kind EvaluationKind) (Evaluation, error)
}

// EvaluatorInput is everything an Evaluator may look at.
type EvaluatorInput struct {
	Challenge  Challenge
	Rubric     RubricVersion
	Submission Submission // opaque content, interpreted only by the implementation
}

// Evaluator judges a submission against the frozen rubric. It is implemented
// per lab; spec 3.11 provides the architecture one. It returns levels and
// text, never a score.
type Evaluator interface {
	Evaluate(ctx context.Context, input EvaluatorInput) (EvaluatorOutput, error)
}

// SubmissionRepository reads Submissions. They are written only through
// AttemptRepository.Submit.
type SubmissionRepository interface {
	// GetByAttempt returns the attempt's submission, or ErrSubmissionNotFound.
	GetByAttempt(ctx context.Context, attemptID string) (Submission, error)
}

// SessionExerciseRepository persists the session-to-challenge links.
type SessionExerciseRepository interface {
	// Create returns ErrSessionExerciseExists if the session is already linked to the challenge.
	Create(ctx context.Context, link SessionExercise) error
	// GetBySessionAndChallenge returns the link, or ErrSessionExerciseNotFound.
	GetBySessionAndChallenge(ctx context.Context, sessionID, challengeID string) (SessionExercise, error)
	ListBySession(ctx context.Context, sessionID string) ([]SessionExercise, error)
}

// SessionOption is a study session as the generation dialog lists it: enough
// to recognise it, never its messages.
type SessionOption struct {
	SessionID  string
	Topic      string
	FolderName string
	StartedAt  time.Time
}

// SessionOptionRepository reads the study sessions a challenge can be
// generated from.
type SessionOptionRepository interface {
	// ListArchLabEnabled returns the study sessions of the folders that have
	// the Architecture Lab enabled, most recently started first.
	ListArchLabEnabled(ctx context.Context) ([]SessionOption, error)
}

// AttemptRecord is an attempt with what its outcome is computed from: its
// evaluations, if it has them, and the rubric criteria it was frozen to.
// Rubric is nil for an attempt without evaluations. The evaluations carry only
// their id, kind, score and the level and insufficient-evidence flag of each
// criterion result: no text.
type AttemptRecord struct {
	Attempt       ChallengeAttempt
	Diagram       *Evaluation
	Understanding *Evaluation
	Rubric        *RubricVersion
}

// AttemptRecordRepository reads the attempts of many challenges at once, so
// the catalog costs a fixed number of queries however many challenges it lists.
type AttemptRecordRepository interface {
	// ListByChallenges returns the attempts of the given challenges, oldest
	// first, grouped by challenge id. A challenge without attempts has no entry.
	ListByChallenges(ctx context.Context, challengeIDs []string) (map[string][]AttemptRecord, error)
}

var (
	// ErrOfferNotFound is returned when no exercise offer matches.
	ErrOfferNotFound = errors.New("exercise offer not found")
	// ErrOfferPending is returned when a session already has a pending
	// exercise offer.
	ErrOfferPending = errors.New("an exercise offer is already pending for this session")
	// ErrArchLabNotEnabled is returned when a challenge is generated from a
	// session whose folder does not have the Architecture Lab enabled.
	ErrArchLabNotEnabled = errors.New("the architecture lab is not enabled for this session's folder")
)

// Offer is a pending exercise offer: the tutor's reply to the user's request
// for an exercise, waiting for Accept or Decline. A resolved offer is
// deleted, so every stored offer is pending.
type Offer struct {
	ID        string
	SessionID string
	MessageID string // the assistant message that carries it
	CreatedAt time.Time
}

// OfferRepository persists the pending offers, at most one per session.
type OfferRepository interface {
	// Create returns ErrOfferPending if the session already has an offer.
	Create(ctx context.Context, offer Offer) error
	// Get returns the offer, or ErrOfferNotFound.
	Get(ctx context.Context, id string) (Offer, error)
	// GetBySession returns the session's pending offer, or ErrOfferNotFound.
	GetBySession(ctx context.Context, sessionID string) (Offer, error)
	// Delete removes the offer. An unknown id is not an error.
	Delete(ctx context.Context, id string) error
}

// CanonicalProblemRepository persists the canonical problems the user
// registered.
type CanonicalProblemRepository interface {
	// Create returns ErrCanonicalProblemNameTaken when either name matches,
	// ignoring case and surrounding spaces, a name of an existing problem.
	Create(ctx context.Context, problem CanonicalProblem) error
	// List returns every problem, oldest first.
	List(ctx context.Context) ([]CanonicalProblem, error)
	// Find returns the problem, or ErrCanonicalProblemNotFound.
	Find(ctx context.Context, id string) (CanonicalProblem, error)
	// DeletionImpact counts what Delete would remove with the problem, or
	// returns ErrCanonicalProblemNotFound.
	DeletionImpact(ctx context.Context, id string) (DeletionImpact, error)
	// Delete removes, in one transaction, the problem with its challenges,
	// their rubrics and every attempt of them. It returns
	// ErrCanonicalProblemNotFound for an unknown id.
	Delete(ctx context.Context, id string) error
}
