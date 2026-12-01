package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/domain/exercise"
)

func newTestProblemRepository(t *testing.T) (*CanonicalProblemRepository, *sql.DB) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "athena.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return NewCanonicalProblemRepository(db), db
}

func newTestProblem(id, nameEN, namePT string) exercise.CanonicalProblem {
	return exercise.CanonicalProblem{
		ID:      id,
		Name:    exercise.LocalizedName{EN: nameEN, PT: namePT},
		Summary: exercise.LocalizedName{EN: nameEN + " summary", PT: namePT + " resumo"},
		Level:   exercise.DifficultyIntermediate,
		Core:    []string{"first line", "second line"},
		Scale: map[exercise.Difficulty]string{
			exercise.DifficultyBeginner:     "small",
			exercise.DifficultyIntermediate: "medium",
			exercise.DifficultyAdvanced:     "large",
		},
		CreatedAt: time.Date(2026, 11, 1, 10, 0, 0, 123456789, time.UTC),
	}
}

func TestCanonicalProblemRepository_CreateThenFind_roundTripsEveryField(t *testing.T) {
	repo, _ := newTestProblemRepository(t)
	ctx := context.Background()
	problem := newTestProblem("p1", "URL shortener", "Encurtador de URL")

	require.NoError(t, repo.Create(ctx, problem))
	got, err := repo.Find(ctx, "p1")

	require.NoError(t, err)
	assert.Equal(t, problem, got)
}

func TestCanonicalProblemRepository_Find_failsForAnUnknownID(t *testing.T) {
	repo, _ := newTestProblemRepository(t)

	_, err := repo.Find(context.Background(), "nope")

	assert.ErrorIs(t, err, exercise.ErrCanonicalProblemNotFound)
}

func TestCanonicalProblemRepository_List_returnsTheProblemsOldestFirst(t *testing.T) {
	repo, _ := newTestProblemRepository(t)
	ctx := context.Background()
	older := newTestProblem("p-older", "Older", "Mais antigo")
	newer := newTestProblem("p-newer", "Newer", "Mais novo")
	newer.CreatedAt = older.CreatedAt.Add(time.Hour)
	require.NoError(t, repo.Create(ctx, newer))
	require.NoError(t, repo.Create(ctx, older))

	got, err := repo.List(ctx)

	require.NoError(t, err)
	assert.Equal(t, []exercise.CanonicalProblem{older, newer}, got)
}

func TestCanonicalProblemRepository_List_isEmptyWhenNothingIsRegistered(t *testing.T) {
	repo, _ := newTestProblemRepository(t)

	got, err := repo.List(context.Background())

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestCanonicalProblemRepository_Create_refusesANameOfAnExistingProblem(t *testing.T) {
	cases := map[string]exercise.CanonicalProblem{
		"same english name":                   newTestProblem("n1", "URL shortener", "Outro"),
		"same portuguese name":                newTestProblem("n2", "Another", "Encurtador de URL"),
		"english name ignoring case":          newTestProblem("n3", "  url SHORTENER ", "Outro"),
		"portuguese name ignoring case":       newTestProblem("n4", "Another", " ENCURTADOR de url "),
		"portuguese name with accents":        newTestProblem("n5", "Another", "ENCURTADOR DE URL"),
		"english name equal to their pt name": newTestProblem("n6", "Encurtador de URL", "Another"),
		"portuguese name equal to their en":   newTestProblem("n7", "Another", "URL shortener"),
	}
	for name, duplicate := range cases {
		t.Run(name, func(t *testing.T) {
			repo, _ := newTestProblemRepository(t)
			ctx := context.Background()
			require.NoError(t, repo.Create(ctx, newTestProblem("p1", "URL shortener", "Encurtador de URL")))

			err := repo.Create(ctx, duplicate)

			assert.ErrorIs(t, err, exercise.ErrCanonicalProblemNameTaken)
			problems, listErr := repo.List(ctx)
			require.NoError(t, listErr)
			assert.Len(t, problems, 1)
		})
	}
}

func TestCanonicalProblemRepository_Create_comparesNamesBeyondASCII(t *testing.T) {
	repo, _ := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "First", "Álbum de fotos")))

	err := repo.Create(ctx, newTestProblem("p2", "Second", "ÁLBUM DE FOTOS"))

	assert.ErrorIs(t, err, exercise.ErrCanonicalProblemNameTaken)
}

func TestCanonicalProblemRepository_Create_foldsCaseTheWayEqualFoldDoes(t *testing.T) {
	repo, _ := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "Search", "Busca")))

	// "ſ" (long s) is the same letter as "s" ignoring case
	err := repo.Create(ctx, newTestProblem("p2", "ſearch", "Outra"))

	assert.ErrorIs(t, err, exercise.ErrCanonicalProblemNameTaken)
}

func TestCanonicalProblemRepository_Create_acceptsAProblemWhoseTwoNamesAreEqual(t *testing.T) {
	repo, _ := newTestProblemRepository(t)

	err := repo.Create(context.Background(), newTestProblem("p1", "Chat", "Chat"))

	assert.NoError(t, err)
}

func TestCanonicalProblemRepository_Create_acceptsTheNameOfADeletedProblem(t *testing.T) {
	repo, _ := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "URL shortener", "Encurtador")))
	require.NoError(t, repo.Delete(ctx, "p1"))

	err := repo.Create(ctx, newTestProblem("p2", "URL shortener", "Encurtador"))

	assert.NoError(t, err)
}

// seedCanonicalLab stores a challenge, its rubric and
// attempts (finished and in progress) with their children, and returns the db.
// Only one attempt may run at a time, so withRunning is true for one problem.
func seedCanonicalLab(t *testing.T, db *sql.DB, problemID string, withRunning bool) {
	t.Helper()
	challenge := problemID + "-challenge"
	rubric, criterion, done, running, evaluation := challenge+"-rv", challenge+"-crit", challenge+"-done", challenge+"-running", challenge+"-eval"
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO challenges (id, type, title, scenario, functional_requirements, non_functional_requirements,
			constraints, objectives, difficulty, topic, origin, canonical_problem_id, created_at, updated_at)
			VALUES (?, 'ARCHITECTURE', 't', 's', '[]', '[]', '[]', '[]', 'BEGINNER', 'x', 'AI', ?, 'now', 'now')`, []any{challenge, problemID}},
		{`INSERT INTO rubric_versions (id, challenge_id, version, base_version, created_at) VALUES (?, ?, 1, 'v1', 'now')`, []any{rubric, challenge}},
		{`INSERT INTO rubric_criteria (id, rubric_version_id, position, key, name, description, weight, source, mandatory, levels)
			VALUES (?, ?, 1, 'k', 'n', 'd', 100, 'BASE', 1, '[]')`, []any{criterion, rubric}},
		{`INSERT INTO challenge_attempts (id, challenge_id, rubric_version_id, state, started_at, deadline)
			VALUES (?, ?, ?, 'FINISHED', 'now', 'later')`, []any{done, challenge, rubric}},
		{`INSERT INTO submissions (id, attempt_id, content_type, content, checksum, submitted_at) VALUES (?, ?, 'x', 'c', 'sum', 'now')`, []any{challenge + "-sub", done}},
		{`INSERT INTO evaluations (id, attempt_id, kind, model, score, summary, strengths, gaps, recommendations, created_at)
			VALUES (?, ?, 'DIAGRAM', 'm', 3, 's', '[]', '[]', '[]', 'now')`, []any{evaluation, done}},
		{`INSERT INTO criterion_results (evaluation_id, criterion_id, level, justification, evidence, insufficient_evidence)
			VALUES (?, ?, 0, 'j', 'e', 0)`, []any{evaluation, criterion}},
		{`INSERT INTO attempt_hints (id, attempt_id, position, content, created_at) VALUES (?, ?, 1, 'h', 'now')`, []any{challenge + "-hint", done}},
		{`INSERT INTO defense_turns (id, attempt_id, position, criterion_id, question, asked_at) VALUES (?, ?, 1, ?, 'q', 'now')`, []any{challenge + "-turn", done, criterion}},
	} {
		_, err := db.Exec(statement.query, statement.args...)
		require.NoError(t, err, statement.query)
	}
	if withRunning {
		_, err := db.Exec(`INSERT INTO challenge_attempts (id, challenge_id, rubric_version_id, state, started_at, deadline)
			VALUES (?, ?, ?, 'IN_PROGRESS', 'now', 'later')`, running, challenge, rubric)
		require.NoError(t, err)
	}
}

func TestCanonicalProblemRepository_DeletionImpact_countsChallengesAndAttempts(t *testing.T) {
	repo, db := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "One", "Um")))
	require.NoError(t, repo.Create(ctx, newTestProblem("p2", "Two", "Dois")))
	seedCanonicalLab(t, db, "p1", true)
	seedCanonicalLab(t, db, "p2", false)

	impact, err := repo.DeletionImpact(ctx, "p1")

	require.NoError(t, err)
	assert.Equal(t, exercise.DeletionImpact{Challenges: 1, Attempts: 2}, impact)
}

func TestCanonicalProblemRepository_DeletionImpact_isZeroForAProblemWithNoChallenge(t *testing.T) {
	repo, _ := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "One", "Um")))

	impact, err := repo.DeletionImpact(ctx, "p1")

	require.NoError(t, err)
	assert.Equal(t, exercise.DeletionImpact{}, impact)
}

func TestCanonicalProblemRepository_DeletionImpact_failsForAnUnknownProblem(t *testing.T) {
	repo, _ := newTestProblemRepository(t)

	_, err := repo.DeletionImpact(context.Background(), "nope")

	assert.ErrorIs(t, err, exercise.ErrCanonicalProblemNotFound)
}

func TestCanonicalProblemRepository_Delete_cascadesToEverythingUnderTheProblemOnly(t *testing.T) {
	// Given two problems, each with a challenge, a rubric and attempts with every child row, plus a practice challenge
	repo, db := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "One", "Um")))
	require.NoError(t, repo.Create(ctx, newTestProblem("p2", "Two", "Dois")))
	seedCanonicalLab(t, db, "p1", true)
	seedCanonicalLab(t, db, "p2", false)
	_, err := db.Exec(`INSERT INTO challenges (id, type, title, scenario, functional_requirements, non_functional_requirements,
		constraints, objectives, difficulty, topic, origin, created_at, updated_at)
		VALUES ('practice', 'ARCHITECTURE', 't', 's', '[]', '[]', '[]', '[]', 'BEGINNER', 'x', 'AI', 'now', 'now')`)
	require.NoError(t, err)

	// When deleting the first problem
	require.NoError(t, repo.Delete(ctx, "p1"))

	// Then it and everything under it are gone, and the other problem and the practice challenge are untouched
	_, findErr := repo.Find(ctx, "p1")
	assert.ErrorIs(t, findErr, exercise.ErrCanonicalProblemNotFound)
	_, otherErr := repo.Find(ctx, "p2")
	assert.NoError(t, otherErr)
	for table, want := range map[string]int{
		"canonical_problems": 1, "challenges": 2, "rubric_versions": 1, "rubric_criteria": 1, "challenge_attempts": 1,
		"submissions": 1, "evaluations": 1, "criterion_results": 1, "attempt_hints": 1, "defense_turns": 1,
	} {
		assert.Equalf(t, want, countTableRows(t, db, table), table)
	}
}

func TestCanonicalProblemRepository_Delete_deletesAProblemWithNoChallenge(t *testing.T) {
	repo, db := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "One", "Um")))

	require.NoError(t, repo.Delete(ctx, "p1"))

	assert.Equal(t, 0, countTableRows(t, db, "canonical_problems"))
}

func TestCanonicalProblemRepository_Delete_failsForAnUnknownProblemAndChangesNothing(t *testing.T) {
	repo, db := newTestProblemRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Create(ctx, newTestProblem("p1", "One", "Um")))
	seedCanonicalLab(t, db, "p1", true)

	err := repo.Delete(ctx, "nope")

	assert.ErrorIs(t, err, exercise.ErrCanonicalProblemNotFound)
	assert.Equal(t, 1, countTableRows(t, db, "challenges"))
}
