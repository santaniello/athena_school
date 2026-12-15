package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	domainreset "github.com/santaniello/athena/internal/domain/reset"
)

// Resetter is the SQLite-backed implementation of reset.Resetter.
type Resetter struct {
	db *sql.DB
}

// NewResetter creates a Resetter backed by db. db must already have its
// migrations applied (see Open).
func NewResetter(db *sql.DB) *Resetter {
	return &Resetter{db: db}
}

// Reset permanently deletes every study session (and its messages), every
// folder, every knowledge-domain row, every Architecture Lab row
// (challenges, rubrics, attempts, submissions, evaluations, hints, defense
// turns, session links and pending offers) and every Interactive Quiz row
// (quizzes, questions, attempts and answers) and the tutor's per-session
// concepts, atomically. With domainreset.ScopeContent usage survives
// detached (session_id set NULL by its own foreign key),
// matching how deleting one session already behaves — see
// TestOpen_migratesLegacyForeignKeysAndDetachesUsageWithoutRemovingIt.
// With domainreset.ScopeFactory the usage history is deleted too, in the
// same transaction (see specs/phases/phase-01-desktop-mvp/16-factory-reset.md).
// Knowledge rows already leave through the sessions' ON DELETE CASCADE; the
// explicit deletes below only make the reset independent of that.
func (r *Resetter) Reset(ctx context.Context, scope domainreset.Scope) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: beginning reset transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	statements := []struct {
		query string
		args  []any
	}{
		// The Interactive Quiz goes first, then the Architecture Lab, each
		// with children before parents: no Phase 3 table cascades (a
		// challenge, a quiz or a mind map is never deleted by anything else),
		// so each level is cleared explicitly.
		{`DELETE FROM study_plan_materials`, nil},
		{`DELETE FROM study_plan_subtopics`, nil},
		{`DELETE FROM study_plan_topics`, nil},
		{`DELETE FROM study_plans`, nil},
		{`DELETE FROM learning_summaries`, nil},
		{`DELETE FROM topic_insights`, nil},
		{`DELETE FROM folder_insights`, nil},
		{`DELETE FROM concept_evidence`, nil},
		{`DELETE FROM session_concepts`, nil},
		{`DELETE FROM mind_map_offers`, nil},
		{`DELETE FROM mind_maps`, nil},
		{`DELETE FROM quiz_answers`, nil},
		{`DELETE FROM quiz_attempts`, nil},
		{`DELETE FROM quiz_questions`, nil},
		{`DELETE FROM quiz_offers`, nil},
		{`DELETE FROM quizzes`, nil},
		{`DELETE FROM defense_turns`, nil},
		{`DELETE FROM attempt_hints`, nil},
		{`DELETE FROM criterion_results`, nil},
		{`DELETE FROM evaluations`, nil},
		{`DELETE FROM submissions`, nil},
		{`DELETE FROM challenge_attempts`, nil},
		{`DELETE FROM session_exercises`, nil},
		{`DELETE FROM exercise_offers`, nil},
		{`DELETE FROM rubric_criteria`, nil},
		{`DELETE FROM rubric_versions`, nil},
		{`DELETE FROM challenges`, nil},
		{`DELETE FROM canonical_problems`, nil},
		{`DELETE FROM sessions`, nil},
		{`DELETE FROM folders`, nil},
		{`DELETE FROM knowledge_items`, nil},
		{`DELETE FROM knowledge_chunks`, nil},
		{`DELETE FROM ingested_files`, nil},
	}
	if scope == domainreset.ScopeFactory {
		statements = append(statements, struct {
			query string
			args  []any
		}{`DELETE FROM usage`, nil})
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt.query, stmt.args...); err != nil {
			return fmt.Errorf("sqlite: resetting local data: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: committing reset transaction: %w", err)
	}
	committed = true
	return nil
}
