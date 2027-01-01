package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstudy "github.com/santaniello/athena/internal/domain/study"
)

var learningSummaryEpoch = time.Date(2026, 12, 13, 9, 0, 0, 123456789, time.UTC)

func newTestLearningSummaryRepository(t *testing.T) (*LearningSummaryRepository, *sql.DB) {
	t.Helper()
	_, db := newTestChallengeRepository(t) // seeds folder-a and session-1
	insertTestSession(t, db, "session-2", "queues")
	return NewLearningSummaryRepository(db), db
}

func newTestLearningSummary(sessionID, content string) domainstudy.LearningSummary {
	return domainstudy.LearningSummary{
		SessionID: sessionID, Content: content, Model: "anthropic/x", Language: "pt",
		Fingerprint: "abc123", CreatedAt: learningSummaryEpoch,
	}
}

func TestLearningSummaryRepository_SaveThenGet_roundTripsEveryField(t *testing.T) {
	// Given a learning summary of a session
	repo, _ := newTestLearningSummaryRepository(t)
	ctx := context.Background()
	original := newTestLearningSummary("session-1", "## Conceitos aprendidos\n- LRU")

	// When storing it and reading it back
	require.NoError(t, repo.Save(ctx, original))
	got, err := repo.Get(ctx, "session-1")

	// Then every field is preserved
	require.NoError(t, err)
	assert.Equal(t, original, got)
}

func TestLearningSummaryRepository_Save_replacesThePreviousSummaryOfTheSession(t *testing.T) {
	// Given a stored summary and another session with its own
	repo, db := newTestLearningSummaryRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newTestLearningSummary("session-1", "Old.")))
	require.NoError(t, repo.Save(ctx, newTestLearningSummary("session-2", "Other session.")))

	// When the first session is saved again
	replacement := newTestLearningSummary("session-1", "New.")
	replacement.Model, replacement.Language, replacement.Fingerprint = "openai/y", "en", "def456"
	replacement.CreatedAt = learningSummaryEpoch.Add(time.Hour)
	require.NoError(t, repo.Save(ctx, replacement))

	// Then only that one changed and there is still one row per session
	got, err := repo.Get(ctx, "session-1")
	require.NoError(t, err)
	assert.Equal(t, replacement, got)
	other, err := repo.Get(ctx, "session-2")
	require.NoError(t, err)
	assert.Equal(t, "Other session.", other.Content)
	var rows int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM learning_summaries`).Scan(&rows))
	assert.Equal(t, 2, rows)
}

func TestLearningSummaryRepository_Get_isNotFoundForASessionWithoutSummary(t *testing.T) {
	// Given no stored summary
	repo, _ := newTestLearningSummaryRepository(t)

	// When reading one
	_, err := repo.Get(context.Background(), "session-1")

	// Then it is ErrLearningSummaryNotFound
	require.ErrorIs(t, err, domainstudy.ErrLearningSummaryNotFound)
}

func TestLearningSummaryRepository_Save_failsForAnUnknownSession(t *testing.T) {
	// Given a session that does not exist
	repo, _ := newTestLearningSummaryRepository(t)

	// When saving a summary for it
	err := repo.Save(context.Background(), newTestLearningSummary("ghost", "X."))

	// Then the foreign key refuses it
	require.Error(t, err)
}

func TestLearningSummaryRepository_isDeletedWithItsSession(t *testing.T) {
	// Given a stored summary
	repo, db := newTestLearningSummaryRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, newTestLearningSummary("session-2", "X.")))

	// When the session is deleted
	_, err := db.Exec(`DELETE FROM sessions WHERE id = 'session-2'`)
	require.NoError(t, err)

	// Then the summary goes with it
	_, err = repo.Get(ctx, "session-2")
	require.ErrorIs(t, err, domainstudy.ErrLearningSummaryNotFound)
}

func TestLearningSummaryRepository_Get_failsOnACorruptTimestamp(t *testing.T) {
	// Given a row whose creation time cannot be parsed
	repo, db := newTestLearningSummaryRepository(t)
	_, err := db.Exec(`INSERT INTO learning_summaries (session_id, content, model, language, fingerprint, created_at)
		VALUES ('session-1', 'c', 'm', 'en', 'f', 'yesterday')`)
	require.NoError(t, err)

	// When reading it
	_, err = repo.Get(context.Background(), "session-1")

	// Then the failure is visible
	require.Error(t, err)
	assert.NotErrorIs(t, err, domainstudy.ErrLearningSummaryNotFound)
}
