package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/santaniello/athena/internal/domain/exercise"
)

// migrations are idempotent DDL/DML steps applied in order on every Open
// call. Additive by design: a new table is a new entry in this slice, no
// version-tracking table needed. Steps beyond a plain CREATE TABLE (e.g.
// adding a column to an existing table) use PRAGMA/conditional logic
// instead of a bare statement, since SQLite has no "ADD COLUMN IF NOT
// EXISTS" and re-running one unconditionally would error on the second
// Open.
var migrations = []func(*sql.DB) error{
	execSQL(`CREATE TABLE IF NOT EXISTS usage (
		id            TEXT PRIMARY KEY,
		session_id    TEXT REFERENCES sessions(id) ON DELETE SET NULL,
		model         TEXT,
		input_tokens  INTEGER,
		output_tokens INTEGER,
		cost          REAL,
		created_at    DATETIME
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS sessions (
		id         TEXT PRIMARY KEY,
		topic      TEXT,
		mode       TEXT,
		started_at DATETIME
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS messages (
		id         TEXT PRIMARY KEY,
		session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		role       TEXT,
		content    TEXT,
		created_at DATETIME
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS folders (
		id         TEXT PRIMARY KEY,
		name       TEXT NOT NULL,
		created_at DATETIME
	)`),
	addSessionsFolderIDColumn,
	addSessionsContextColumns,
	migrateSessionForeignKeyActions,
	repairSessionsWithInvalidFolder,
	addSessionsGoalColumn,
	// dropAccountsTable removes the local login/account table: no other
	// table ever referenced it by foreign key, and the app is now a
	// single-user local install identified by ~/.athena/profile.json, not
	// by an account row. IF EXISTS keeps this safe to re-run on every Open
	// (a fresh install never created the table in the first place). See
	// specs/phases/phase-01-desktop-mvp/12-remove-local-login.md.
	execSQL(`DROP TABLE IF EXISTS accounts`),
	// message_sources persists the local-knowledge Sources that backed one
	// completed assistant message, so they survive a resume instead of
	// only existing as the transient "study:sources" event. chunk_id/
	// item_id are NOT NULL — retrieval.go never produces a Source with
	// either blank. See
	// specs/phases/phase-02-knowledge-engine/09-persistent-provenance.md.
	execSQL(`CREATE TABLE IF NOT EXISTS message_sources (
		message_id  TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		position    INTEGER NOT NULL,
		chunk_id    TEXT NOT NULL,
		item_id     TEXT NOT NULL,
		source_type TEXT NOT NULL,
		file_path   TEXT NOT NULL DEFAULT '',
		heading     TEXT NOT NULL DEFAULT '',
		concept     TEXT NOT NULL DEFAULT '',
		score       REAL NOT NULL,
		excerpt     TEXT NOT NULL,
		PRIMARY KEY (message_id, position)
	)`),
	dropFoldersIsDefaultColumn,
	addFoldersArchLabEnabledColumn,
	addSessionsFolderIDCascade,
	migrateKnowledgeToDocumentsOnly,
	// knowledge_documents stores a document's full imported text, kept apart
	// from knowledge_items so item reads (retrieval touches them) never drag
	// it along. Additive: knowledge_chunks/ingested_files are untouched, and
	// a document imported before this migration simply has no row here yet
	// (see addKnowledgeChunksOffsetColumns and
	// specs/phases/phase-02-knowledge-engine/18-notebooklm-style-citations.md
	// decision 8).
	execSQL(`CREATE TABLE IF NOT EXISTS knowledge_documents (
		item_id    TEXT PRIMARY KEY,
		session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		content    TEXT NOT NULL
	)`),
	addKnowledgeChunksOffsetColumns,
	// conversation_summaries holds the single current incremental summary of
	// a session (spec 2.24). It is a derived artifact: messages stay the
	// source of truth. Deleting the covered message drops the summary, which
	// is consistent because messages are only deleted with their session.
	execSQL(`CREATE TABLE IF NOT EXISTS conversation_summaries (
		session_id              TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
		content                 TEXT NOT NULL,
		covers_until_message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		token_estimate          INTEGER NOT NULL,
		updated_at              DATETIME NOT NULL
	)`),
	// idx_messages_session_created serves the paged history reads and
	// ListAfter, which filter by session and order by (created_at, rowid):
	// the rowid is implicitly the last column of every index. messages had
	// no index before (spec 2.26).
	execSQL(`CREATE INDEX IF NOT EXISTS idx_messages_session_created ON messages(session_id, created_at)`),
	// challenges are Architecture Lab problems that outlive the study session
	// they came from: source_session_id is nullable with ON DELETE SET NULL
	// (never CASCADE) and topic is a snapshot, so deleting the session keeps
	// the challenge and what the catalog filters by. Timestamps are
	// fixed-width UTC text, so ordering by them is lexicographic. See
	// specs/phases/phase-03-architecture-lab/01-challenge-domain-and-persistence.md.
	execSQL(`CREATE TABLE IF NOT EXISTS challenges (
		id                          TEXT PRIMARY KEY,
		type                        TEXT NOT NULL,
		title                       TEXT NOT NULL,
		scenario                    TEXT NOT NULL,
		functional_requirements     TEXT NOT NULL,
		non_functional_requirements TEXT NOT NULL,
		constraints                 TEXT NOT NULL,
		objectives                  TEXT NOT NULL,
		difficulty                  TEXT NOT NULL,
		topic                       TEXT NOT NULL,
		source_session_id           TEXT REFERENCES sessions(id) ON DELETE SET NULL,
		origin                      TEXT NOT NULL,
		created_at                  TEXT NOT NULL,
		updated_at                  TEXT NOT NULL
	)`),
	execSQL(`CREATE INDEX IF NOT EXISTS idx_challenges_topic ON challenges(topic)`),
	execSQL(`CREATE INDEX IF NOT EXISTS idx_challenges_difficulty ON challenges(difficulty)`),
	// rubric_versions/rubric_criteria hold the immutable, merged rubric of a
	// challenge (base + challenge criteria, weights summing to 100). Neither
	// table cascades: a challenge is never deleted and rubric history must
	// never disappear as a side effect. levels is a JSON array of 5 strings.
	// See specs/phases/phase-03-architecture-lab/02-rubrics.md.
	execSQL(`CREATE TABLE IF NOT EXISTS rubric_versions (
		id           TEXT PRIMARY KEY,
		challenge_id TEXT NOT NULL REFERENCES challenges(id),
		version      INTEGER NOT NULL,
		base_version TEXT NOT NULL,
		created_at   TEXT NOT NULL,
		UNIQUE (challenge_id, version)
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS rubric_criteria (
		id                TEXT PRIMARY KEY,
		rubric_version_id TEXT NOT NULL REFERENCES rubric_versions(id),
		position          INTEGER NOT NULL,
		key               TEXT NOT NULL,
		name              TEXT NOT NULL,
		description       TEXT NOT NULL,
		weight            INTEGER NOT NULL,
		source            TEXT NOT NULL,
		mandatory         INTEGER NOT NULL,
		levels            TEXT NOT NULL,
		UNIQUE (rubric_version_id, key),
		UNIQUE (rubric_version_id, position)
	)`),
	// Spec 3.3: attempts, submissions and the session link. time_limit_minutes
	// defaults to the intermediate 45 for challenges stored before it existed.
	// session_exercises cascades from sessions (and their messages) while
	// challenge_attempts only SET NULL on the link, and nothing cascades from
	// attempts or submissions, so a deleted session never takes history with
	// it. The partial unique index keeps the "one exam running" rule in the
	// database, not only in the service. See
	// specs/phases/phase-03-architecture-lab/03-attempts-and-session-link.md.
	addChallengesTimeLimitColumn,
	execSQL(`CREATE TABLE IF NOT EXISTS session_exercises (
		id           TEXT PRIMARY KEY,
		session_id   TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		challenge_id TEXT NOT NULL REFERENCES challenges(id),
		message_id   TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		created_at   TEXT NOT NULL,
		UNIQUE (session_id, challenge_id)
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS challenge_attempts (
		id                  TEXT PRIMARY KEY,
		challenge_id        TEXT NOT NULL REFERENCES challenges(id),
		rubric_version_id   TEXT NOT NULL REFERENCES rubric_versions(id),
		session_exercise_id TEXT REFERENCES session_exercises(id) ON DELETE SET NULL,
		state               TEXT NOT NULL,
		started_at          TEXT NOT NULL,
		deadline            TEXT NOT NULL,
		submitted_at        TEXT,
		submit_reason       TEXT
	)`),
	execSQL(`CREATE INDEX IF NOT EXISTS idx_attempts_challenge ON challenge_attempts(challenge_id)`),
	execSQL(`CREATE UNIQUE INDEX IF NOT EXISTS idx_attempts_one_in_progress ON challenge_attempts(state) WHERE state = 'IN_PROGRESS'`),
	execSQL(`CREATE TABLE IF NOT EXISTS submissions (
		id           TEXT PRIMARY KEY,
		attempt_id   TEXT NOT NULL UNIQUE REFERENCES challenge_attempts(id),
		content_type TEXT NOT NULL,
		content      TEXT NOT NULL,
		checksum     TEXT NOT NULL,
		submitted_at TEXT NOT NULL
	)`),
	// Spec 3.5: the evaluation engine. challenge_attempts keeps why the last
	// evaluation failed; evaluations and criterion_results are final and,
	// like every Phase 3 table, nothing cascades: they only disappear with an
	// unfinished attempt, deleted explicitly. strengths, gaps and
	// recommendations are JSON arrays (see jsonlist.go). See
	// specs/phases/phase-03-architecture-lab/05-evaluation-engine.md.
	addAttemptsFailureReasonColumn,
	// Spec 3.6: the minimum passing score frozen on the attempt when its
	// diagram evaluation completes; NULL until then. See
	// specs/phases/phase-03-architecture-lab/06-completion-rules.md.
	addAttemptsPassScoreColumn,
	execSQL(`CREATE TABLE IF NOT EXISTS evaluations (
		id              TEXT PRIMARY KEY,
		attempt_id      TEXT NOT NULL REFERENCES challenge_attempts(id),
		kind            TEXT NOT NULL,
		model           TEXT NOT NULL,
		score           INTEGER NOT NULL,
		summary         TEXT NOT NULL,
		strengths       TEXT NOT NULL,
		gaps            TEXT NOT NULL,
		recommendations TEXT NOT NULL,
		created_at      TEXT NOT NULL,
		UNIQUE (attempt_id, kind)
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS criterion_results (
		evaluation_id         TEXT NOT NULL REFERENCES evaluations(id),
		criterion_id          TEXT NOT NULL REFERENCES rubric_criteria(id),
		level                 INTEGER NOT NULL,
		justification         TEXT NOT NULL,
		evidence              TEXT NOT NULL,
		insufficient_evidence INTEGER NOT NULL,
		PRIMARY KEY (evaluation_id, criterion_id)
	)`),
	// Spec 3.10.1: the tutor's hints during an attempt. Like every Phase 3
	// table nothing cascades: they only disappear with an unfinished attempt,
	// deleted explicitly. UNIQUE (attempt_id, position) and the position range
	// back the cap of exercise.MaxHints. See
	// specs/phases/phase-03-architecture-lab/10-01-tutor-hints.md.
	execSQL(fmt.Sprintf(`CREATE TABLE IF NOT EXISTS attempt_hints (
		id         TEXT PRIMARY KEY,
		attempt_id TEXT NOT NULL REFERENCES challenge_attempts(id),
		position   INTEGER NOT NULL CHECK (position BETWEEN 1 AND %d),
		content    TEXT NOT NULL,
		created_at TEXT NOT NULL,
		UNIQUE (attempt_id, position)
	)`, exercise.MaxHints)),
	// Spec 3.12: the defense. challenges gains the number of questions the tutor
	// asks, and defense_turns holds each question with its answer. Like every
	// Phase 3 table nothing cascades: turns only disappear with an unfinished
	// attempt, deleted explicitly. See
	// specs/phases/phase-03-architecture-lab/12-architecture-defense.md.
	addChallengesDefenseQuestionsColumn,
	// challenges.kind is INTERVIEW or PRACTICE. Challenges stored before it
	// existed are interviews. A practice challenge may have a time limit of 0
	// (untimed), so its attempts store a zero deadline. See
	// specs/phases/phase-03-architecture-lab/18-practice-challenges.md.
	addChallengesKindColumn,
	// challenges.starter_diagram is the diagram a practice attempt starts
	// from. Challenges stored before it existed open blank. See
	// specs/phases/phase-03-architecture-lab/19-practice-starter-diagram.md.
	addChallengesStarterDiagramColumn,
	// challenges.canonical_problem_id names the canonical problem a generated
	// interview is about; empty for everything else. The partial unique index
	// keeps one challenge per problem and difficulty even when two generations
	// race. See specs/phases/phase-07-improve-arch-lab/03-canonical-interviews.md.
	addChallengesCanonicalProblemColumn,
	execSQL(`CREATE UNIQUE INDEX IF NOT EXISTS idx_challenges_canonical
		ON challenges(canonical_problem_id, difficulty) WHERE canonical_problem_id <> ''`),
	execSQL(`CREATE TABLE IF NOT EXISTS defense_turns (
		id           TEXT PRIMARY KEY,
		attempt_id   TEXT NOT NULL REFERENCES challenge_attempts(id),
		position     INTEGER NOT NULL,
		criterion_id TEXT NOT NULL REFERENCES rubric_criteria(id),
		question     TEXT NOT NULL,
		answer       TEXT NOT NULL DEFAULT '',
		asked_at     TEXT NOT NULL,
		answered_at  TEXT,
		UNIQUE (attempt_id, position)
	)`),
	// Spec 7.4: the canonical problems are user data. The first time the table
	// is created, the interviews of the removed built-in problems go with their
	// rubrics and attempts: their slugs no longer exist. See
	// specs/phases/phase-07-improve-arch-lab/04-registered-canonical-problems.md.
	createCanonicalProblemsTable,
	// Spec 3.14: the pending exercise offers of the study chat. UNIQUE on the
	// session keeps "one pending offer" in the database; a resolved offer is
	// deleted, so every row is pending, and it goes with its session or its
	// message. See
	// specs/phases/phase-03-architecture-lab/14-ai-challenge-generation.md.
	execSQL(`CREATE TABLE IF NOT EXISTS exercise_offers (
		id         TEXT PRIMARY KEY,
		session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL,
		UNIQUE (session_id)
	)`),
	// Interactive Quiz (spec 3.21). A quiz keeps its session_id and a title
	// snapshot with no foreign key, so it outlives its session: only an explicit
	// delete removes it. Everything under a quiz cascades from it, and answers
	// also cascade from their question. options is a JSON list of strings, and
	// selected_index is NULL for a blank answer. See
	// specs/phases/phase-03-architecture-lab/21-interactive-quiz-core.md.
	execSQL(`CREATE TABLE IF NOT EXISTS quizzes (
		id            TEXT PRIMARY KEY,
		session_id    TEXT NOT NULL,
		session_title TEXT NOT NULL,
		difficulty    TEXT NOT NULL,
		created_at    TEXT NOT NULL
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS quiz_questions (
		id            TEXT PRIMARY KEY,
		quiz_id       TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
		position      INTEGER NOT NULL,
		kind          TEXT NOT NULL,
		prompt        TEXT NOT NULL,
		options       TEXT NOT NULL,
		correct_index INTEGER NOT NULL,
		explanation   TEXT NOT NULL,
		UNIQUE (quiz_id, position)
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS quiz_attempts (
		id            TEXT PRIMARY KEY,
		quiz_id       TEXT NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
		correct_count INTEGER NOT NULL,
		total         INTEGER NOT NULL,
		score         REAL NOT NULL,
		finished_at   TEXT NOT NULL
	)`),
	execSQL(`CREATE INDEX IF NOT EXISTS idx_quiz_attempts_quiz_finished ON quiz_attempts (quiz_id, finished_at)`),
	execSQL(`CREATE TABLE IF NOT EXISTS quiz_answers (
		attempt_id     TEXT NOT NULL REFERENCES quiz_attempts(id) ON DELETE CASCADE,
		question_id    TEXT NOT NULL REFERENCES quiz_questions(id) ON DELETE CASCADE,
		position       INTEGER NOT NULL,
		selected_index INTEGER,
		correct        INTEGER NOT NULL,
		PRIMARY KEY (attempt_id, question_id)
	)`),
	// Spec 3.23: the quiz offers of the study chat, shaped like exercise_offers
	// and kept apart from it so neither context knows the other. A quiz born
	// from an offer keeps the message id in quizzes.message_id, with no foreign
	// key: the quiz outlives its session and its messages. See
	// specs/phases/phase-03-architecture-lab/23-interactive-quiz-chat-offer.md.
	execSQL(`CREATE TABLE IF NOT EXISTS quiz_offers (
		id         TEXT PRIMARY KEY,
		session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL,
		UNIQUE (session_id)
	)`),
	addQuizzesMessageIDColumn,
	execSQL(`CREATE INDEX IF NOT EXISTS idx_quizzes_session_message ON quizzes (session_id, message_id)`),
	// Mind Map (spec 3.24). Like a quiz, a mind map outlives its session:
	// session_id has no foreign key and session_title is a snapshot, so only an
	// explicit delete removes a map. message_id is the chat message whose offer
	// produced the map (NULL for one generated from the menu), also with no
	// foreign key. tree is the model's JSON and diagram_xml
	// the draw.io document the user edits. mind_map_offers is shaped like
	// quiz_offers and kept apart from it. See
	// specs/phases/phase-03-architecture-lab/24-mind-map.md.
	execSQL(`CREATE TABLE IF NOT EXISTS mind_maps (
		id            TEXT PRIMARY KEY,
		session_id    TEXT NOT NULL,
		session_title TEXT NOT NULL,
		title         TEXT NOT NULL,
		tree          TEXT NOT NULL,
		diagram_xml   TEXT NOT NULL,
		message_id    TEXT,
		created_at    TEXT NOT NULL,
		updated_at    TEXT NOT NULL
	)`),
	// FindByMessage filters on message_id alone, so it leads the index.
	execSQL(`CREATE INDEX IF NOT EXISTS idx_mind_maps_message_session ON mind_maps (message_id, session_id)`),
	execSQL(`CREATE TABLE IF NOT EXISTS mind_map_offers (
		id         TEXT PRIMARY KEY,
		session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL,
		UNIQUE (session_id)
	)`),
	// session_concepts is the tutor's pedagogical state: one row per concept
	// per session, outside the message history. updated_at is fixed-width UTC
	// text (see conceptTimeLayout), so ordering by it is lexicographic. See
	// specs/phases/phase-04-tutor/02-pedagogical-state.md.
	execSQL(`CREATE TABLE IF NOT EXISTS session_concepts (
		session_id       TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		name             TEXT NOT NULL,
		status           TEXT NOT NULL CHECK (status IN
		                   ('NOT_ASSESSED','INTRODUCED','PARTIALLY_UNDERSTOOD','DEMONSTRATED','NEEDS_REVIEW')),
		last_strategy    TEXT NOT NULL DEFAULT '',
		assistance_count INTEGER NOT NULL DEFAULT 0,
		evidence_count   INTEGER NOT NULL DEFAULT 0,
		updated_at       TEXT NOT NULL,
		PRIMARY KEY (session_id, name)
	)`),
	addSessionConceptsDisplayNameColumn,
	// concept_evidence is one proof per turn in which the user's own message
	// showed something about a concept, tied to the two messages behind it.
	// The composite key makes a proof follow its concept (eviction, session
	// delete); both message ids are NOT NULL, so a proof never exists without
	// them. See specs/phases/phase-04-tutor/04-evidence-and-session-summary.md.
	execSQL(`CREATE TABLE IF NOT EXISTS concept_evidence (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id       TEXT NOT NULL,
		concept          TEXT NOT NULL,
		assessment       TEXT NOT NULL CHECK (assessment IN ('CORRECT','PARTIALLY_CORRECT','INCORRECT')),
		description      TEXT NOT NULL DEFAULT '',
		assisted         INTEGER NOT NULL DEFAULT 0,
		user_message_id  TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		reply_message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
		created_at       TEXT NOT NULL,
		FOREIGN KEY (session_id, concept) REFERENCES session_concepts(session_id, name) ON DELETE CASCADE
	)`),
	execSQL(`CREATE INDEX IF NOT EXISTS idx_concept_evidence_session_concept ON concept_evidence (session_id, concept, created_at)`),
	// topic_insights is the latest Athena Insights of a Progress topic, which
	// is a session: one row per session, replaced when generated again and
	// deleted with it. analysis is the plain text of the sentences; payload is
	// the JSON of the analysis and the recommendations with their citations.
	// fingerprint is the hash of the evidence it was written from, to tell when
	// it is stale. See specs/phases/phase-05-progress/04-topic-insights.md.
	execSQL(`CREATE TABLE IF NOT EXISTS topic_insights (
		session_id  TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
		analysis    TEXT NOT NULL,
		payload     TEXT NOT NULL,
		model       TEXT NOT NULL,
		language    TEXT NOT NULL,
		fingerprint TEXT NOT NULL,
		created_at  TEXT NOT NULL
	)`),
	// folder_insights is the latest Athena Insights of a Progress folder, with
	// the same columns as topic_insights; its fingerprint covers the folder's
	// set of sessions and each one's own fingerprint. See
	// specs/phases/phase-05-progress/05-folder-insights.md.
	execSQL(`CREATE TABLE IF NOT EXISTS folder_insights (
		folder_id   TEXT PRIMARY KEY REFERENCES folders(id) ON DELETE CASCADE,
		analysis    TEXT NOT NULL,
		payload     TEXT NOT NULL,
		model       TEXT NOT NULL,
		language    TEXT NOT NULL,
		fingerprint TEXT NOT NULL,
		created_at  TEXT NOT NULL
	)`),
	// study_plans and their children hold the yearly Study Plan: one plan per
	// year, independent from folders and sessions; deleting a plan or a topic
	// cascades. See specs/phases/phase-08-study-plan/01-plan-domain-and-persistence.md.
	execSQL(`CREATE TABLE IF NOT EXISTS study_plans (
		id         TEXT PRIMARY KEY,
		year       INTEGER NOT NULL UNIQUE,
		created_at TEXT NOT NULL
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS study_plan_topics (
		id          TEXT PRIMARY KEY,
		plan_id     TEXT NOT NULL REFERENCES study_plans(id) ON DELETE CASCADE,
		title       TEXT NOT NULL,
		start_month INTEGER NOT NULL CHECK (start_month BETWEEN 1 AND 12),
		end_month   INTEGER NOT NULL CHECK (end_month BETWEEN 1 AND 12),
		status      TEXT NOT NULL CHECK (status IN ('NOT_STARTED', 'IN_PROGRESS', 'DONE', 'DROPPED')),
		created_at  TEXT NOT NULL,
		CHECK (start_month <= end_month)
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS study_plan_subtopics (
		id       TEXT PRIMARY KEY,
		topic_id TEXT NOT NULL REFERENCES study_plan_topics(id) ON DELETE CASCADE,
		title    TEXT NOT NULL,
		status   TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'IN_PROGRESS', 'DONE')),
		position INTEGER NOT NULL,
		UNIQUE (topic_id, position)
	)`),
	execSQL(`CREATE TABLE IF NOT EXISTS study_plan_materials (
		id         TEXT PRIMARY KEY,
		topic_id   TEXT NOT NULL REFERENCES study_plan_topics(id) ON DELETE CASCADE,
		kind       TEXT NOT NULL CHECK (kind IN ('COURSE', 'BOOK', 'ARTICLE', 'VIDEO', 'OTHER')),
		title      TEXT NOT NULL,
		url        TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`),
	// learning_summaries is the latest Learning summary of a study session:
	// one row per session, replaced when generated again and deleted with it.
	// fingerprint is the hash of the input it was written from, to tell when
	// it is stale. See
	// specs/phases/phase-04-tutor/06-learning-summary-domain-and-persistence.md.
	execSQL(`CREATE TABLE IF NOT EXISTS learning_summaries (
		session_id  TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
		content     TEXT NOT NULL,
		model       TEXT NOT NULL,
		language    TEXT NOT NULL,
		fingerprint TEXT NOT NULL,
		created_at  TEXT NOT NULL
	)`),
	// A subtopic has a status instead of a done flag, and a topic has at most
	// one subtopic IN_PROGRESS. See
	// specs/phases/phase-08-study-plan/03-subtopic-in-progress.md.
	migrateStudyPlanSubtopicsStatus,
	execSQL(`CREATE UNIQUE INDEX IF NOT EXISTS idx_study_plan_subtopics_in_progress
		ON study_plan_subtopics (topic_id) WHERE status = 'IN_PROGRESS'`),
}

// migrateStudyPlanSubtopicsStatus turns the done flag of a database from before
// spec 8.3 into the status column: done becomes DONE, the rest PENDING, and no
// subtopic starts IN_PROGRESS. A database already on status is left as is.
func migrateStudyPlanSubtopicsStatus(db *sql.DB) (err error) {
	has, err := hasColumn(db, "study_plan_subtopics", "done")
	if err != nil || !has {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("sqlite: rolling back transaction: %w", rbErr))
		}
	}()
	for _, stmt := range []string{
		`ALTER TABLE study_plan_subtopics ADD COLUMN status TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'IN_PROGRESS', 'DONE'))`,
		`UPDATE study_plan_subtopics SET status = 'DONE' WHERE done <> 0`,
		`ALTER TABLE study_plan_subtopics DROP COLUMN done`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addSessionConceptsDisplayNameColumn adds session_concepts.display_name, the
// spelling of the latest report, if it does not already exist. name stays the
// normalized identity; rows written before the column show it. See
// specs/phases/phase-05-progress/02-topic-detail.md.
func addSessionConceptsDisplayNameColumn(db *sql.DB) error {
	has, err := hasColumn(db, "session_concepts", "display_name")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE session_concepts ADD COLUMN display_name TEXT NOT NULL DEFAULT ''`)
	return err
}

// addQuizzesMessageIDColumn adds quizzes.message_id if it does not already
// exist (SQLite has no "ADD COLUMN IF NOT EXISTS"). Quizzes stored before it
// existed came from the menu and have none.
func addQuizzesMessageIDColumn(db *sql.DB) error {
	has, err := hasColumn(db, "quizzes", "message_id")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE quizzes ADD COLUMN message_id TEXT`)
	return err
}

// addAttemptsFailureReasonColumn adds challenge_attempts.failure_reason if it
// does not already exist (SQLite has no "ADD COLUMN IF NOT EXISTS").
func addAttemptsFailureReasonColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenge_attempts", "failure_reason")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE challenge_attempts ADD COLUMN failure_reason TEXT`)
	return err
}

// addAttemptsPassScoreColumn adds challenge_attempts.pass_score if it does not
// already exist (SQLite has no "ADD COLUMN IF NOT EXISTS").
func addAttemptsPassScoreColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenge_attempts", "pass_score")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE challenge_attempts ADD COLUMN pass_score INTEGER`)
	return err
}

// addChallengesTimeLimitColumn adds challenges.time_limit_minutes if it does
// not already exist (SQLite has no "ADD COLUMN IF NOT EXISTS").
func addChallengesTimeLimitColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenges", "time_limit_minutes")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE challenges ADD COLUMN time_limit_minutes INTEGER NOT NULL DEFAULT 45`)
	return err
}

// addChallengesDefenseQuestionsColumn adds challenges.defense_questions if it
// does not already exist (SQLite has no "ADD COLUMN IF NOT EXISTS"). Stored
// challenges get the default of five questions.
func addChallengesDefenseQuestionsColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenges", "defense_questions")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(fmt.Sprintf(
		`ALTER TABLE challenges ADD COLUMN defense_questions INTEGER NOT NULL DEFAULT %d CHECK (defense_questions BETWEEN %d AND %d)`,
		exercise.DefaultDefenseQuestions, exercise.MinDefenseQuestions, exercise.MaxDefenseQuestions))
	return err
}

// addChallengesKindColumn adds challenges.kind if it does not already exist
// (SQLite has no "ADD COLUMN IF NOT EXISTS"). Stored challenges become
// interviews.
func addChallengesKindColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenges", "kind")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE challenges ADD COLUMN kind TEXT NOT NULL DEFAULT 'INTERVIEW' CHECK (kind IN ('INTERVIEW', 'PRACTICE'))`)
	return err
}

// addChallengesStarterDiagramColumn adds challenges.starter_diagram if it does
// not already exist (SQLite has no "ADD COLUMN IF NOT EXISTS"). Stored
// challenges get an empty one.
func addChallengesStarterDiagramColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenges", "starter_diagram")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE challenges ADD COLUMN starter_diagram TEXT NOT NULL DEFAULT ''`)
	return err
}

// addChallengesCanonicalProblemColumn adds challenges.canonical_problem_id if
// it does not already exist (SQLite has no "ADD COLUMN IF NOT EXISTS").
// Stored challenges get an empty one.
func addChallengesCanonicalProblemColumn(db *sql.DB) error {
	has, err := hasColumn(db, "challenges", "canonical_problem_id")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE challenges ADD COLUMN canonical_problem_id TEXT NOT NULL DEFAULT ''`)
	return err
}

// addSessionsFolderIDColumn adds sessions.folder_id if it does not already
// exist (SQLite has no "ADD COLUMN IF NOT EXISTS"). The repair for rows
// left with a missing/dangling folder_id lives separately in
// repairSessionsWithInvalidFolder, positioned after
// migrateSessionForeignKeyActions in the migrations slice — see that
// function's comment for why.
func addSessionsFolderIDColumn(db *sql.DB) error {
	hasFolderID, err := sessionsHasFolderIDColumn(db)
	if err != nil {
		return err
	}
	if hasFolderID {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE sessions ADD COLUMN folder_id TEXT REFERENCES folders(id)`)
	return err
}

// repairSessionsWithInvalidFolder deletes any session whose folder_id is
// missing, empty, or points at a folder that no longer exists — there is no
// fallback folder left to reassign it to, so folder_id is always either
// populated and valid or the row is gone. Its messages go with it via the
// ON DELETE CASCADE already declared on messages.session_id by this point
// (see below for why it's positioned here). This repair runs unconditionally
// on every Open, not gated behind migrateSessionForeignKeyActions's own
// readiness check: that migration only rebuilds messages/usage once, so a
// session that goes stale afterward (e.g. a partial restore of just the
// sessions table from an older backup) would never be repaired if this
// lived there instead.
//
// It runs after migrateSessionForeignKeyActions, not alongside
// addSessionsFolderIDColumn near the top of the slice: deleting a stale
// session here can be the parent side of a usage row that predates
// migrateSessionForeignKeyActions's SET NULL upgrade, and a plain
// REFERENCES sessions(id) with no ON DELETE action blocks the delete
// entirely under foreign_keys=ON. Running after that upgrade guarantees
// usage.session_id already detaches instead of blocking.
func repairSessionsWithInvalidFolder(db *sql.DB) error {
	// Only sessions are deleted explicitly — messages.session_id already
	// declares ON DELETE CASCADE by this point (this runs right after
	// migrateSessionForeignKeyActions, which guarantees it), so the
	// database removes their messages in the same operation.
	_, err := db.Exec(`DELETE FROM sessions WHERE
		folder_id IS NULL
		OR folder_id = ''
		OR NOT EXISTS (SELECT 1 FROM folders WHERE folders.id = sessions.folder_id)`)
	return err
}

// dropFoldersIsDefaultColumn removes folders.is_default: there is no
// concept of a default/fallback folder any more, so the column is dead
// weight. Guarded by hasColumn so a fresh install — whose folders table
// never had the column — is a no-op.
//
// Rebuilt via create-under-a-temporary-name/copy/drop-old/rename-into-place,
// deliberately NOT the more obvious rename-old-away/create/copy/drop-old
// order: sessions.folder_id references folders(id), and renaming folders
// away would make SQLite silently rewrite that reference to the temporary
// name, leaving it dangling forever once the temporary table is dropped
// and breaking every later query against sessions. Renaming a fresh
// temporary table (that nothing references) into the now-free "folders"
// name at the end avoids that rewrite entirely. foreign_keys is also
// disabled for the rebuild: with it on, dropping "folders" while sessions
// still references it (NO ACTION at this point in the migration order) can
// itself fail the whole migration with a constraint error, even though
// nothing here actually touches sessions' rows or schema. See
// specs/phases/phase-01-desktop-mvp/15-remove-default-folder.md.
func dropFoldersIsDefaultColumn(db *sql.DB) error {
	hasIsDefault, err := hasColumn(db, "folders", "is_default")
	if err != nil {
		return err
	}
	if !hasIsDefault {
		return nil
	}

	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("sqlite: disabling foreign keys for folders.is_default removal: %w", err)
	}
	defer func() { _, _ = db.Exec(`PRAGMA foreign_keys = ON`) }()

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("sqlite: beginning folders.is_default removal: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	statements := []string{
		`CREATE TABLE folders_without_is_default (
			id         TEXT PRIMARY KEY,
			name       TEXT NOT NULL,
			created_at DATETIME
		)`,
		`INSERT INTO folders_without_is_default (id, name, created_at)
		 SELECT id, name, created_at FROM folders`,
		`DROP TABLE folders`,
		`ALTER TABLE folders_without_is_default RENAME TO folders`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("sqlite: removing folders.is_default: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: committing folders.is_default removal: %w", err)
	}
	committed = true
	return nil
}

// addFoldersArchLabEnabledColumn adds folders.arch_lab_enabled if it does not
// already exist (SQLite has no "ADD COLUMN IF NOT EXISTS"). Every existing
// folder comes out disabled: the user enables the folders that hold
// architecture study. See
// specs/phases/phase-07-improve-arch-lab/01-arch-lab-per-folder.md.
func addFoldersArchLabEnabledColumn(db *sql.DB) error {
	has, err := hasColumn(db, "folders", "arch_lab_enabled")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE folders ADD COLUMN arch_lab_enabled INTEGER NOT NULL DEFAULT 0`)
	return err
}

// addSessionsFolderIDCascade upgrades sessions.folder_id to
// NOT NULL ... ON DELETE CASCADE against folders(id): deleting a folder now
// deletes its sessions (see application/folder.DeleteFolder), so the schema
// must agree instead of leaving that invariant to application code alone.
// NOT NULL was never declarable when the column was first added via a plain
// ALTER TABLE ADD COLUMN (see addSessionsFolderIDColumn) — SQLite only
// allows that with a table rebuild, which this migration already is. Safe
// because repairSessionsWithInvalidFolder, positioned earlier in the
// migrations slice, has already deleted every session with a missing
// folder_id by the time this runs. Guarded by hasForeignKeyDeleteAction so
// an already-migrated database is a no-op.
//
// Rebuilt via create-under-a-temporary-name/copy/drop-old/rename-into-place
// — see dropFoldersIsDefaultColumn's comment for why, applied here to
// sessions instead of folders: renaming sessions away would leave
// messages.session_id and usage.session_id permanently dangling once the
// temporary table is dropped, breaking every later query against them.
// foreign_keys is disabled for the same reason as there: dropping
// "sessions" while messages/usage still reference it would otherwise
// cascade-delete or block on their rows, even though nothing here touches
// their data. See specs/phases/phase-01-desktop-mvp/15-remove-default-folder.md.
func addSessionsFolderIDCascade(db *sql.DB) error {
	ready, err := hasForeignKeyDeleteAction(db, "sessions", "folder_id", "folders", "CASCADE")
	if err != nil {
		return err
	}
	if ready {
		return nil
	}

	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("sqlite: disabling foreign keys for sessions.folder_id cascade migration: %w", err)
	}
	defer func() { _, _ = db.Exec(`PRAGMA foreign_keys = ON`) }()

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("sqlite: beginning sessions.folder_id cascade migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	statements := []string{
		`CREATE TABLE sessions_with_folder_cascade (
			id                   TEXT PRIMARY KEY,
			topic                TEXT,
			mode                 TEXT,
			started_at           DATETIME,
			folder_id            TEXT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
			context_state        TEXT NOT NULL DEFAULT 'normal',
			context_model        TEXT NOT NULL DEFAULT '',
			context_used_tokens  INTEGER NOT NULL DEFAULT 0,
			context_length       INTEGER NOT NULL DEFAULT 0,
			context_estimated    INTEGER NOT NULL DEFAULT 0,
			goal                 TEXT NOT NULL DEFAULT ''
		)`,
		`INSERT INTO sessions_with_folder_cascade (
			id, topic, mode, started_at, folder_id,
			context_state, context_model, context_used_tokens, context_length, context_estimated, goal
		 )
		 SELECT id, topic, mode, started_at, folder_id,
			context_state, context_model, context_used_tokens, context_length, context_estimated, goal
		 FROM sessions`,
		`DROP TABLE sessions`,
		`ALTER TABLE sessions_with_folder_cascade RENAME TO sessions`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("sqlite: migrating sessions.folder_id cascade: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: committing sessions.folder_id cascade migration: %w", err)
	}
	committed = true
	return nil
}

// sessionsHasFolderIDColumn reports whether the sessions table already has
// a folder_id column.
func sessionsHasFolderIDColumn(db *sql.DB) (bool, error) {
	return hasColumn(db, "sessions", "folder_id")
}

// addSessionsContextColumns adds the sessions.context_* columns (see
// specs/phases/phase-02-knowledge-engine/06-study-context-limits.md) if
// they do not already exist. Unlike addSessionsFolderIDColumn, every
// column here declares a NOT NULL DEFAULT, which SQLite backfills onto
// existing rows as part of ADD COLUMN itself — no separate UPDATE pass is
// needed.
func addSessionsContextColumns(db *sql.DB) error {
	columns := []struct{ name, ddl string }{
		{"context_state", `ALTER TABLE sessions ADD COLUMN context_state TEXT NOT NULL DEFAULT 'normal'`},
		{"context_model", `ALTER TABLE sessions ADD COLUMN context_model TEXT NOT NULL DEFAULT ''`},
		{"context_used_tokens", `ALTER TABLE sessions ADD COLUMN context_used_tokens INTEGER NOT NULL DEFAULT 0`},
		{"context_length", `ALTER TABLE sessions ADD COLUMN context_length INTEGER NOT NULL DEFAULT 0`},
		{"context_estimated", `ALTER TABLE sessions ADD COLUMN context_estimated INTEGER NOT NULL DEFAULT 0`},
	}
	for _, column := range columns {
		has, err := hasColumn(db, "sessions", column.name)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := db.Exec(column.ddl); err != nil {
			return err
		}
	}
	return nil
}

// addSessionsGoalColumn adds sessions.goal if it does not already exist. It
// declares NOT NULL DEFAULT ”, which SQLite backfills onto existing rows as
// part of ADD COLUMN itself, so a session created before this column existed
// simply has goal = ” — see
// specs/phases/phase-01-desktop-mvp/14-session-goal.md for why that renders
// no "Goal: ..." fragment in the system prompt instead of falling back to
// anything else.
func addSessionsGoalColumn(db *sql.DB) error {
	has, err := hasColumn(db, "sessions", "goal")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE sessions ADD COLUMN goal TEXT NOT NULL DEFAULT ''`)
	return err
}

// hasColumn reports whether table already has a column named column.
func hasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dfltValue sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// migrateSessionForeignKeyActions upgrades the two pre-enforcement session
// relationships to their ownership semantics: messages are owned by their
// session, while usage remains as an unattributed financial record after a
// session is deleted. Only a message or usage row with no owning session at
// all is removed, before the tables are rebuilt; sessions.folder_id itself
// is repaired separately, unconditionally, by addSessionsFolderIDColumn.
func migrateSessionForeignKeyActions(db *sql.DB) error {
	messagesReady, err := hasForeignKeyDeleteAction(db, "messages", "session_id", "sessions", "CASCADE")
	if err != nil {
		return err
	}
	usageReady, err := hasForeignKeyDeleteAction(db, "usage", "session_id", "sessions", "SET NULL")
	if err != nil {
		return err
	}
	if messagesReady && usageReady {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("sqlite: beginning session foreign-key migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	statements := []string{
		`DELETE FROM messages
		 WHERE session_id IS NULL
		    OR session_id = ''
		    OR NOT EXISTS (SELECT 1 FROM sessions WHERE sessions.id = messages.session_id)`,
		`UPDATE usage SET session_id = NULL
		 WHERE session_id IS NOT NULL
		   AND (session_id = ''
		        OR NOT EXISTS (SELECT 1 FROM sessions WHERE sessions.id = usage.session_id))`,
		`ALTER TABLE messages RENAME TO messages_before_foreign_keys`,
		`CREATE TABLE messages (
			id         TEXT PRIMARY KEY,
			session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			role       TEXT,
			content    TEXT,
			created_at DATETIME
		)`,
		`INSERT INTO messages (id, session_id, role, content, created_at)
		 SELECT id, session_id, role, content, created_at FROM messages_before_foreign_keys`,
		`DROP TABLE messages_before_foreign_keys`,
		`ALTER TABLE usage RENAME TO usage_before_foreign_keys`,
		`CREATE TABLE usage (
			id            TEXT PRIMARY KEY,
			session_id    TEXT REFERENCES sessions(id) ON DELETE SET NULL,
			model         TEXT,
			input_tokens  INTEGER,
			output_tokens INTEGER,
			cost          REAL,
			created_at    DATETIME
		)`,
		`INSERT INTO usage (id, session_id, model, input_tokens, output_tokens, cost, created_at)
		 SELECT id, session_id, model, input_tokens, output_tokens, cost, created_at
		 FROM usage_before_foreign_keys`,
		`DROP TABLE usage_before_foreign_keys`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("sqlite: migrating session foreign keys: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: committing session foreign-key migration: %w", err)
	}
	committed = true
	return nil
}

func hasForeignKeyDeleteAction(db *sql.DB, table, fromColumn, referencedTable, action string) (bool, error) {
	rows, err := db.Query(`PRAGMA foreign_key_list(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var id, sequence int
		var target, from, to, onUpdate, onDelete, match string
		if err := rows.Scan(&id, &sequence, &target, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			return false, err
		}
		if target == referencedTable && from == fromColumn && onDelete == action {
			return true, nil
		}
	}
	return false, rows.Err()
}

// execSQL adapts a plain DDL/DML statement, unconditionally safe to
// re-run (CREATE TABLE IF NOT EXISTS, INSERT OR IGNORE, ...), to the
// migration step signature.
func execSQL(stmt string) func(*sql.DB) error {
	return func(db *sql.DB) error {
		_, err := db.Exec(stmt)
		return err
	}
}

// documentsOnlyKnowledgeSchema is the final shape of the knowledge tables:
// a session owns its imported documents (knowledge_items is the record that
// owns each document's chunks), their chunks and their dedup state.
var documentsOnlyKnowledgeSchema = []string{
	`CREATE TABLE knowledge_items (
		id               TEXT PRIMARY KEY,
		session_id       TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		topic            TEXT,
		concept          TEXT,
		definition       TEXT,
		properties       TEXT, -- JSON array
		trade_offs       TEXT, -- JSON array
		related_concepts TEXT, -- JSON array
		source           TEXT,
		created_at       DATETIME,
		updated_at       DATETIME
	)`,
	`CREATE INDEX idx_knowledge_items_session_id ON knowledge_items(session_id)`,
	`CREATE TABLE knowledge_chunks (
		id              TEXT PRIMARY KEY,
		session_id      TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		source          TEXT,
		topic           TEXT,
		item_id         TEXT,
		source_path     TEXT, -- canonical absolute identity of the imported document
		file_path       TEXT, -- stable first-import relative/display path
		heading         TEXT,
		content         TEXT,
		embedding       BLOB, -- tightly-packed little-endian float32
		embedding_model TEXT NOT NULL,
		created_at      DATETIME
	)`,
	`CREATE INDEX idx_knowledge_chunks_session_id ON knowledge_chunks(session_id)`,
	`CREATE INDEX idx_knowledge_chunks_file_path ON knowledge_chunks(file_path)`,
	`CREATE INDEX idx_knowledge_chunks_item_id ON knowledge_chunks(item_id)`,
	`CREATE INDEX idx_knowledge_chunks_source_path ON knowledge_chunks(session_id, source_path)`,
	`CREATE TABLE ingested_files (
		session_id      TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
		source_path     TEXT NOT NULL,
		file_path       TEXT NOT NULL,
		mtime_unix_nano INTEGER NOT NULL,
		embedding_model TEXT NOT NULL,
		chunk_count     INTEGER NOT NULL,
		item_id         TEXT NOT NULL,
		ingested_at     DATETIME,
		PRIMARY KEY (session_id, source_path)
	)`,
}

// knowledgeTablesToRebuild lists every table migrateKnowledgeToDocumentsOnly
// drops before it creates the final schema, children before the tables they
// reference. The first five only conversation extraction used.
var knowledgeTablesToRebuild = []string{
	"knowledge_reconciliation_evidence",
	"knowledge_reconciliation_proposals",
	"knowledge_item_relations",
	"knowledge_item_evidence",
	"knowledge_evidence",
	"knowledge_chunks",
	"knowledge_items",
	"ingested_files",
}

// migrateKnowledgeToDocumentsOnly leaves the knowledge tables in their final,
// documents-only shape: no status, no normalized concept, no item-staleness
// column, and none of the tables conversation extraction used (evidence,
// relations, reconciliation proposals). It runs only while knowledge_items is
// not already in that shape — a fresh database, or one from before this
// change — so the knowledge tables are never rebuilt twice.
//
// Rows are discarded on purpose: nothing is deployed anywhere it must
// survive and the only database in use held no imported documents, so there
// is no copy path (see decision 6 of
// specs/phases/phase-02-knowledge-engine/16-remove-conversation-extraction.md,
// which follows the same call spec 15 made). Sessions, messages and
// message_sources are untouched; a message_sources row that names a dropped
// item keeps rendering from its own stored columns.
//
// The knowledge tables' CREATE statements live only here — earlier steps must
// never create them, or every Open would bring the dropped tables back before
// this step could run again. It sits after every sessions rebuild
// (addSessionsFolderIDCascade) because dropping and recreating sessions
// cascades into whatever references it.
func migrateKnowledgeToDocumentsOnly(db *sql.DB) error {
	owned, err := hasColumn(db, "knowledge_items", "session_id")
	if err != nil {
		return err
	}
	hasStatus, err := hasColumn(db, "knowledge_items", "status")
	if err != nil {
		return err
	}
	if owned && !hasStatus {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("sqlite: beginning documents-only knowledge migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	statements := make([]string, 0, len(knowledgeTablesToRebuild)+len(documentsOnlyKnowledgeSchema))
	for _, table := range knowledgeTablesToRebuild {
		statements = append(statements, `DROP TABLE IF EXISTS `+table)
	}
	statements = append(statements, documentsOnlyKnowledgeSchema...)
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("sqlite: migrating knowledge to documents only: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: committing documents-only knowledge migration: %w", err)
	}
	committed = true
	return nil
}

// addKnowledgeChunksOffsetColumns adds knowledge_chunks.start_offset/
// end_offset if they do not already exist (SQLite has no "ADD COLUMN IF NOT
// EXISTS"). Both are nullable with no default: a chunk imported before this
// migration has no offsets and keeps loading as such — see
// specs/phases/phase-02-knowledge-engine/18-notebooklm-style-citations.md
// decision 8.
func addKnowledgeChunksOffsetColumns(db *sql.DB) error {
	for _, column := range []string{"start_offset", "end_offset"} {
		has, err := hasColumn(db, "knowledge_chunks", column)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := db.Exec(`ALTER TABLE knowledge_chunks ADD COLUMN ` + column + ` INTEGER`); err != nil {
			return err
		}
	}
	return nil
}

// createCanonicalProblemsTable creates canonical_problems. When the table did
// not exist yet, it first drops the interviews that name a built-in problem of
// before spec 7.4 (children first): no registered problem can own them. A table
// that exists is never revisited, so interviews generated for registered
// problems are safe.
func createCanonicalProblemsTable(db *sql.DB) error {
	var existing int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'canonical_problems'`).Scan(&existing); err != nil {
		return fmt.Errorf("sqlite: checking canonical_problems table: %w", err)
	}
	if existing == 0 {
		if err := deleteCanonicalChallengesWhere(context.Background(), db, `1 = 1`); err != nil {
			return fmt.Errorf("sqlite: dropping built-in canonical interviews: %w", err)
		}
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS canonical_problems (
		id         TEXT PRIMARY KEY,
		name_en    TEXT NOT NULL,
		name_pt    TEXT NOT NULL,
		summary_en TEXT NOT NULL,
		summary_pt TEXT NOT NULL,
		level      TEXT NOT NULL,
		core       TEXT NOT NULL, -- JSON array of strings
		scale      TEXT NOT NULL, -- JSON object keyed by difficulty
		created_at TEXT NOT NULL
	)`)
	return err
}
