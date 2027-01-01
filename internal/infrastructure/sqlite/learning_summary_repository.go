package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

// LearningSummaryRepository is the SQLite-backed implementation of
// domainstudy.LearningSummaryRepository.
type LearningSummaryRepository struct {
	db *sql.DB
}

// NewLearningSummaryRepository creates a LearningSummaryRepository backed by
// db. db must already have its migrations applied (see Open).
func NewLearningSummaryRepository(db *sql.DB) *LearningSummaryRepository {
	return &LearningSummaryRepository{db: db}
}

// Save stores the learning summary of its session, replacing the previous
// one. The session must exist.
func (r *LearningSummaryRepository) Save(ctx context.Context, summary domainstudy.LearningSummary) error {
	_, err := execer(ctx, r.db).ExecContext(ctx,
		`INSERT INTO learning_summaries (session_id, content, model, language, fingerprint, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(session_id) DO UPDATE SET content = excluded.content, model = excluded.model,
		   language = excluded.language, fingerprint = excluded.fingerprint, created_at = excluded.created_at`,
		summary.SessionID, summary.Content, summary.Model, summary.Language, summary.Fingerprint,
		formatChallengeTime(summary.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("sqlite: saving learning summary: %w", err)
	}
	return nil
}

// Get returns the learning summary of the session, or
// domainstudy.ErrLearningSummaryNotFound.
func (r *LearningSummaryRepository) Get(ctx context.Context, sessionID string) (domainstudy.LearningSummary, error) {
	summary := domainstudy.LearningSummary{SessionID: sessionID}
	var created string
	err := execer(ctx, r.db).QueryRowContext(ctx,
		`SELECT content, model, language, fingerprint, created_at FROM learning_summaries WHERE session_id = ?`, sessionID,
	).Scan(&summary.Content, &summary.Model, &summary.Language, &summary.Fingerprint, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return domainstudy.LearningSummary{}, domainstudy.ErrLearningSummaryNotFound
	}
	if err != nil {
		return domainstudy.LearningSummary{}, fmt.Errorf("sqlite: reading learning summary: %w", err)
	}
	if summary.CreatedAt, err = parseChallengeTime(created); err != nil {
		return domainstudy.LearningSummary{}, fmt.Errorf("sqlite: reading learning summary of %q: %w", sessionID, err)
	}
	return summary, nil
}
