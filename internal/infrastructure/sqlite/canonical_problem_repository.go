package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/santaniello/athena/internal/domain/exercise"
)

const canonicalProblemColumns = `id, name_en, name_pt, summary_en, summary_pt, level, core, scale, created_at`

// CanonicalProblemRepository is the SQLite-backed implementation of
// exercise.CanonicalProblemRepository.
type CanonicalProblemRepository struct {
	db *sql.DB
}

// NewCanonicalProblemRepository creates a CanonicalProblemRepository backed by
// db. db must already have its migrations applied (see Open).
func NewCanonicalProblemRepository(db *sql.DB) *CanonicalProblemRepository {
	return &CanonicalProblemRepository{db: db}
}

// Create stores the problem. The name check and the insert share one
// transaction. Names are compared in Go, not in SQL, because SQLite's lower()
// folds only ASCII.
func (r *CanonicalProblemRepository) Create(ctx context.Context, problem exercise.CanonicalProblem) error {
	core, err := marshalStringList(problem.Core)
	if err != nil {
		return err
	}
	scale, err := json.Marshal(problem.Scale)
	if err != nil {
		return fmt.Errorf("sqlite: encoding problem scale: %w", err)
	}
	err = withTx(ctx, r.db, func(q sqlExecer) error {
		if err := ensureProblemNamesFree(ctx, q, problem); err != nil {
			return err
		}
		_, err := q.ExecContext(ctx,
			`INSERT INTO canonical_problems (`+canonicalProblemColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			problem.ID, problem.Name.EN, problem.Name.PT, problem.Summary.EN, problem.Summary.PT,
			string(problem.Level), core, string(scale), problem.CreatedAt.UTC().Format(challengeTimeLayout))
		return err
	})
	if errors.Is(err, exercise.ErrCanonicalProblemNameTaken) {
		return err
	}
	if err != nil {
		return fmt.Errorf("sqlite: creating canonical problem: %w", err)
	}
	return nil
}

func ensureProblemNamesFree(ctx context.Context, q sqlExecer, problem exercise.CanonicalProblem) error {
	rows, err := q.QueryContext(ctx, `SELECT name_en, name_pt FROM canonical_problems`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	taken := map[string]bool{}
	for rows.Next() {
		var en, pt string
		if err := rows.Scan(&en, &pt); err != nil {
			return err
		}
		taken[exercise.CanonicalProblemNameKey(en)] = true
		taken[exercise.CanonicalProblemNameKey(pt)] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if taken[exercise.CanonicalProblemNameKey(problem.Name.EN)] || taken[exercise.CanonicalProblemNameKey(problem.Name.PT)] {
		return exercise.ErrCanonicalProblemNameTaken
	}
	return nil
}

// List returns every problem, oldest first.
func (r *CanonicalProblemRepository) List(ctx context.Context) ([]exercise.CanonicalProblem, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+canonicalProblemColumns+` FROM canonical_problems ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing canonical problems: %w", err)
	}
	defer func() { _ = rows.Close() }()
	problems := []exercise.CanonicalProblem{}
	for rows.Next() {
		problem, err := scanCanonicalProblem(rows)
		if err != nil {
			return nil, err
		}
		problems = append(problems, problem)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterating canonical problems: %w", err)
	}
	return problems, nil
}

// Find returns the problem, or exercise.ErrCanonicalProblemNotFound.
func (r *CanonicalProblemRepository) Find(ctx context.Context, id string) (exercise.CanonicalProblem, error) {
	problem, err := scanCanonicalProblem(execer(ctx, r.db).QueryRowContext(ctx,
		`SELECT `+canonicalProblemColumns+` FROM canonical_problems WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return exercise.CanonicalProblem{}, exercise.ErrCanonicalProblemNotFound
	}
	if err != nil {
		return exercise.CanonicalProblem{}, fmt.Errorf("sqlite: finding canonical problem: %w", err)
	}
	return problem, nil
}

func scanCanonicalProblem(row rowScanner) (exercise.CanonicalProblem, error) {
	var (
		p                 exercise.CanonicalProblem
		level, core, text string
		createdAt         string
	)
	if err := row.Scan(&p.ID, &p.Name.EN, &p.Name.PT, &p.Summary.EN, &p.Summary.PT, &level, &core, &text, &createdAt); err != nil {
		return exercise.CanonicalProblem{}, err
	}
	p.Level = exercise.Difficulty(level)
	var err error
	if p.Core, err = unmarshalStringList(core); err != nil {
		return exercise.CanonicalProblem{}, err
	}
	if err := json.Unmarshal([]byte(text), &p.Scale); err != nil {
		return exercise.CanonicalProblem{}, fmt.Errorf("sqlite: decoding problem scale: %w", err)
	}
	if p.CreatedAt, err = time.Parse(challengeTimeLayout, createdAt); err != nil {
		return exercise.CanonicalProblem{}, fmt.Errorf("sqlite: decoding problem time: %w", err)
	}
	return p, nil
}

// DeletionImpact counts the challenges of the problem and the attempts of those
// challenges.
func (r *CanonicalProblemRepository) DeletionImpact(ctx context.Context, id string) (exercise.DeletionImpact, error) {
	if _, err := r.Find(ctx, id); err != nil {
		return exercise.DeletionImpact{}, err
	}
	q := execer(ctx, r.db)
	var impact exercise.DeletionImpact
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM challenges WHERE canonical_problem_id = ?`, id).Scan(&impact.Challenges); err != nil {
		return exercise.DeletionImpact{}, fmt.Errorf("sqlite: counting problem challenges: %w", err)
	}
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM challenge_attempts WHERE challenge_id IN (SELECT id FROM challenges WHERE canonical_problem_id = ?)`, id,
	).Scan(&impact.Attempts); err != nil {
		return exercise.DeletionImpact{}, fmt.Errorf("sqlite: counting problem attempts: %w", err)
	}
	return impact, nil
}

// Delete removes the problem with its challenges, their rubrics and every
// attempt of them, children first, in one transaction.
func (r *CanonicalProblemRepository) Delete(ctx context.Context, id string) error {
	err := withTx(ctx, r.db, func(q sqlExecer) error {
		var found int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM canonical_problems WHERE id = ?`, id).Scan(&found); err != nil {
			return err
		}
		if found == 0 {
			return exercise.ErrCanonicalProblemNotFound
		}
		if err := deleteCanonicalChallengesWhere(ctx, q, `canonical_problem_id = ?`, id); err != nil {
			return err
		}
		_, err := q.ExecContext(ctx, `DELETE FROM canonical_problems WHERE id = ?`, id)
		return err
	})
	if errors.Is(err, exercise.ErrCanonicalProblemNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("sqlite: deleting canonical problem: %w", err)
	}
	return nil
}

// deleteCanonicalChallengesWhere deletes the interview challenges a fixed SQL
// condition selects, with their attempts, rubric criteria and versions, children
// first, since nothing cascades. Its values travel as bound args.
func deleteCanonicalChallengesWhere(ctx context.Context, q sqlExecer, condition string, args ...any) error {
	challengeIDs := `SELECT id FROM challenges WHERE canonical_problem_id <> '' AND ` + condition
	if _, err := deleteAttemptsWhere(ctx, q, `challenge_id IN (`+challengeIDs+`)`, args...); err != nil {
		return err
	}
	for _, statement := range []string{
		`DELETE FROM session_exercises WHERE challenge_id IN (` + challengeIDs + `)`,
		`DELETE FROM rubric_criteria WHERE rubric_version_id IN (SELECT id FROM rubric_versions WHERE challenge_id IN (` + challengeIDs + `))`,
		`DELETE FROM rubric_versions WHERE challenge_id IN (` + challengeIDs + `)`,
		`DELETE FROM challenges WHERE canonical_problem_id <> '' AND ` + condition,
	} {
		if _, err := q.ExecContext(ctx, statement, args...); err != nil {
			return err
		}
	}
	return nil
}
