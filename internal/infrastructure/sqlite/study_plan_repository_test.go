package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainreset "github.com/santaniello/athena/internal/domain/reset"
	"github.com/santaniello/athena/internal/domain/studyplan"
)

var studyPlanEpoch = time.Date(2026, 12, 5, 9, 0, 0, 123456789, time.UTC)

func newTestStudyPlanRepository(t *testing.T) (*StudyPlanRepository, *sql.DB) {
	t.Helper()
	db := newTestDB(t)
	return NewStudyPlanRepository(db), db
}

func seedStudyPlan(t *testing.T, repo *StudyPlanRepository, year int, planID string) {
	t.Helper()
	require.NoError(t, repo.CreatePlan(context.Background(), studyplan.Plan{ID: planID, Year: year, CreatedAt: studyPlanEpoch}))
}

func seedStudyTopic(t *testing.T, repo *StudyPlanRepository, planID, topicID string, start, end int, at time.Time) studyplan.Topic {
	t.Helper()
	topic := studyplan.Topic{ID: topicID, PlanID: planID, Title: "Topic " + topicID, StartMonth: start, EndMonth: end, Status: studyplan.StatusInProgress, CreatedAt: at}
	require.NoError(t, repo.CreateTopic(context.Background(), topic))
	return topic
}

func countStudyPlanRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM `+table).Scan(&count))
	return count
}

func TestStudyPlanRepository_GetPlan_roundTripsTopicsSubtopicsAndMaterials(t *testing.T) {
	// Given a 2026 plan with a topic holding two subtopics and two materials
	repo, _ := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	topic := seedStudyTopic(t, repo, "p1", "t1", 2, 4, studyPlanEpoch)
	subs := []studyplan.Subtopic{
		{ID: "s1", TopicID: "t1", Title: "Pods", Status: studyplan.SubtopicDone, Position: 0},
		{ID: "s2", TopicID: "t1", Title: "Helm", Status: studyplan.SubtopicInProgress, Position: 1},
	}
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", subs))
	book := studyplan.Material{ID: "m1", TopicID: "t1", Kind: studyplan.KindBook, Title: "DDIA", URL: "", CreatedAt: studyPlanEpoch}
	course := studyplan.Material{ID: "m2", TopicID: "t1", Kind: studyplan.KindCourse, Title: "Course", URL: "https://example.com", CreatedAt: studyPlanEpoch.Add(time.Second)}
	require.NoError(t, repo.CreateMaterial(ctx, course))
	require.NoError(t, repo.CreateMaterial(ctx, book))

	// When the plan is read
	plan, err := repo.GetPlan(ctx, 2026)

	// Then every field comes back, subtopics by position and materials by creation
	require.NoError(t, err)
	topic.Subtopics = subs
	topic.Materials = []studyplan.Material{book, course}
	assert.Equal(t, studyplan.Plan{ID: "p1", Year: 2026, CreatedAt: studyPlanEpoch, Topics: []studyplan.Topic{topic}}, plan)
}

func TestStudyPlanRepository_GetPlan_onlyReturnsTheYearsTopics(t *testing.T) {
	// Given plans for 2026 and 2027 with a topic each
	repo, _ := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyPlan(t, repo, 2027, "p2")
	seedStudyTopic(t, repo, "p1", "t1", 1, 2, studyPlanEpoch)
	seedStudyTopic(t, repo, "p2", "t2", 3, 4, studyPlanEpoch)

	// When 2027 is read
	plan, err := repo.GetPlan(ctx, 2027)

	// Then it holds only its own topic, with empty checklists
	require.NoError(t, err)
	require.Len(t, plan.Topics, 1)
	assert.Equal(t, "t2", plan.Topics[0].ID)
	assert.Empty(t, plan.Topics[0].Subtopics)
	assert.Empty(t, plan.Topics[0].Materials)
}

func TestStudyPlanRepository_GetPlan_reportsAMissingYear(t *testing.T) {
	// Given no plan
	repo, _ := newTestStudyPlanRepository(t)

	// When 2028 is read, Then it is not found
	_, err := repo.GetPlan(context.Background(), 2028)
	assert.ErrorIs(t, err, studyplan.ErrPlanNotFound)
}

func TestStudyPlanRepository_CreatePlan_refusesASecondPlanForTheYear(t *testing.T) {
	// Given a plan for 2026
	repo, _ := newTestStudyPlanRepository(t)
	seedStudyPlan(t, repo, 2026, "p1")

	// When another one is created for 2026
	err := repo.CreatePlan(context.Background(), studyplan.Plan{ID: "p2", Year: 2026, CreatedAt: studyPlanEpoch})

	// Then the year already has one
	assert.ErrorIs(t, err, studyplan.ErrPlanExists)
}

func TestStudyPlanRepository_DeletePlan_cascadesAndKeepsOtherYears(t *testing.T) {
	// Given 2026 and 2027 plans, the 2027 one with a topic, a subtopic and a material
	repo, db := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyPlan(t, repo, 2027, "p2")
	seedStudyTopic(t, repo, "p1", "keep", 1, 1, studyPlanEpoch)
	seedStudyTopic(t, repo, "p2", "t2", 1, 1, studyPlanEpoch)
	require.NoError(t, repo.SaveSubtopics(ctx, "t2", []studyplan.Subtopic{{ID: "s1", TopicID: "t2", Title: "x", Status: studyplan.SubtopicPending}}))
	require.NoError(t, repo.CreateMaterial(ctx, studyplan.Material{ID: "m1", TopicID: "t2", Kind: studyplan.KindOther, Title: "x", CreatedAt: studyPlanEpoch}))

	// When the 2027 plan is deleted
	require.NoError(t, repo.DeletePlan(ctx, 2027))

	// Then everything in it is gone, 2026 stays, and 2027 can be created again
	_, err := repo.GetPlan(ctx, 2027)
	assert.ErrorIs(t, err, studyplan.ErrPlanNotFound)
	assert.Equal(t, 1, countStudyPlanRows(t, db, "study_plan_topics"))
	assert.Equal(t, 0, countStudyPlanRows(t, db, "study_plan_subtopics"))
	assert.Equal(t, 0, countStudyPlanRows(t, db, "study_plan_materials"))
	kept, err := repo.GetPlan(ctx, 2026)
	require.NoError(t, err)
	assert.Len(t, kept.Topics, 1)
	seedStudyPlan(t, repo, 2027, "p3")
}

func TestStudyPlanRepository_DeletePlan_reportsAMissingYear(t *testing.T) {
	// Given no plan
	repo, _ := newTestStudyPlanRepository(t)

	// When 2030 is deleted, Then it is not found
	assert.ErrorIs(t, repo.DeletePlan(context.Background(), 2030), studyplan.ErrPlanNotFound)
}

func TestStudyPlanRepository_UpdateTopic(t *testing.T) {
	// Given a stored topic
	repo, _ := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	topic := seedStudyTopic(t, repo, "p1", "t1", 2, 4, studyPlanEpoch)

	// When its title, months and status change
	topic.Title, topic.StartMonth, topic.EndMonth, topic.Status = "K8s", 3, 6, studyplan.StatusDropped
	require.NoError(t, repo.UpdateTopic(ctx, topic))

	// Then they are stored and the creation time stays
	got, err := repo.GetTopic(ctx, "t1")
	require.NoError(t, err)
	assert.Equal(t, topic, got)

	// And a missing topic is reported
	topic.ID = "zzz"
	assert.ErrorIs(t, repo.UpdateTopic(ctx, topic), studyplan.ErrTopicNotFound)
}

func TestStudyPlanRepository_GetTopic_reportsAMissingTopic(t *testing.T) {
	// Given no topic
	repo, _ := newTestStudyPlanRepository(t)

	// When one is read, Then it is not found
	_, err := repo.GetTopic(context.Background(), "zzz")
	assert.ErrorIs(t, err, studyplan.ErrTopicNotFound)
}

func TestStudyPlanRepository_DeleteTopic_cascadesItsChecklistAndMaterials(t *testing.T) {
	// Given a topic with a subtopic and a material
	repo, db := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", []studyplan.Subtopic{{ID: "s1", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "x"}}))
	require.NoError(t, repo.CreateMaterial(ctx, studyplan.Material{ID: "m1", TopicID: "t1", Kind: studyplan.KindOther, Title: "x", CreatedAt: studyPlanEpoch}))

	// When the topic is deleted
	require.NoError(t, repo.DeleteTopic(ctx, "t1"))

	// Then its rows are gone and a second delete is reported
	assert.Equal(t, 0, countStudyPlanRows(t, db, "study_plan_subtopics"))
	assert.Equal(t, 0, countStudyPlanRows(t, db, "study_plan_materials"))
	assert.ErrorIs(t, repo.DeleteTopic(ctx, "t1"), studyplan.ErrTopicNotFound)
}

func TestStudyPlanRepository_SaveSubtopics_replacesTheWholeChecklist(t *testing.T) {
	// Given a topic with three subtopics
	repo, _ := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", []studyplan.Subtopic{
		{ID: "a", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "A", Position: 0},
		{ID: "b", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "B", Position: 1},
		{ID: "c", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "C", Position: 2},
	}))

	// When it is saved swapped and without "c"
	want := []studyplan.Subtopic{
		{ID: "b", TopicID: "t1", Title: "B", Status: studyplan.SubtopicDone, Position: 0},
		{ID: "a", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "A", Position: 1},
	}
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", want))

	// Then the stored checklist is exactly the new one
	got, err := repo.GetTopic(ctx, "t1")
	require.NoError(t, err)
	assert.Equal(t, want, got.Subtopics)
}

func TestStudyPlanRepository_SaveSubtopics_keepsTheOldChecklistWhenAWriteFails(t *testing.T) {
	// Given a topic with two subtopics
	repo, _ := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	old := []studyplan.Subtopic{
		{ID: "a", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "A", Position: 0},
		{ID: "b", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "B", Position: 1},
	}
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", old))

	// When a new checklist fails on its second insert, after the old rows were deleted
	err := repo.SaveSubtopics(ctx, "t1", []studyplan.Subtopic{
		{ID: "x", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "X", Position: 0},
		{ID: "y", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "Y", Position: 0},
	})

	// Then the save fails and the old checklist is intact
	require.Error(t, err)
	got, err := repo.GetTopic(ctx, "t1")
	require.NoError(t, err)
	assert.Equal(t, old, got.Subtopics)
}

func TestStudyPlanRepository_SaveSubtopics_reportsAMissingTopic(t *testing.T) {
	// Given no topic
	repo, _ := newTestStudyPlanRepository(t)

	// When a checklist is saved for it, Then it is not found
	err := repo.SaveSubtopics(context.Background(), "zzz", []studyplan.Subtopic{{ID: "a", TopicID: "zzz", Title: "A", Status: studyplan.SubtopicPending}})
	assert.ErrorIs(t, err, studyplan.ErrTopicNotFound)
}

func TestStudyPlanRepository_Materials(t *testing.T) {
	// Given a topic with a material
	repo, _ := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	material := studyplan.Material{ID: "m1", TopicID: "t1", Kind: studyplan.KindBook, Title: "DDIA", CreatedAt: studyPlanEpoch}
	require.NoError(t, repo.CreateMaterial(ctx, material))

	// When it is updated
	require.NoError(t, repo.UpdateMaterial(ctx, studyplan.Material{ID: "m1", Kind: studyplan.KindVideo, Title: "Talk", URL: "https://example.com/v"}))

	// Then the kind, title and link change and the topic and creation time stay
	got, err := repo.GetTopic(ctx, "t1")
	require.NoError(t, err)
	assert.Equal(t, []studyplan.Material{{ID: "m1", TopicID: "t1", Kind: studyplan.KindVideo, Title: "Talk", URL: "https://example.com/v", CreatedAt: studyPlanEpoch}}, got.Materials)

	// And deleting it leaves none, a second time is reported, as is updating a missing one
	require.NoError(t, repo.DeleteMaterial(ctx, "m1"))
	assert.ErrorIs(t, repo.DeleteMaterial(ctx, "m1"), studyplan.ErrMaterialNotFound)
	assert.ErrorIs(t, repo.UpdateMaterial(ctx, material), studyplan.ErrMaterialNotFound)
}

func TestStudyPlanRepository_CreateMaterial_reportsAMissingTopic(t *testing.T) {
	// Given no topic
	repo, _ := newTestStudyPlanRepository(t)

	// When a material is added to it, Then the topic is not found
	err := repo.CreateMaterial(context.Background(), studyplan.Material{ID: "m1", TopicID: "zzz", Kind: studyplan.KindOther, Title: "x", CreatedAt: studyPlanEpoch})
	assert.ErrorIs(t, err, studyplan.ErrTopicNotFound)
}

func TestStudyPlanSchema_rejectsInvalidMonthsStatusesAndKinds(t *testing.T) {
	// Given a plan
	repo, db := newTestStudyPlanRepository(t)
	seedStudyPlan(t, repo, 2026, "p1")

	// When rows break the domain rules directly, Then the constraints refuse them
	for _, row := range [][]any{{0, 3, "DONE"}, {2, 13, "DONE"}, {5, 4, "DONE"}, {1, 2, "PAUSED"}} {
		_, err := db.Exec(`INSERT INTO study_plan_topics (id, plan_id, title, start_month, end_month, status, created_at) VALUES ('x', 'p1', 't', ?, ?, ?, '')`, row...)
		assert.Error(t, err, row)
	}
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	_, err := db.Exec(`INSERT INTO study_plan_materials (id, topic_id, kind, title, url, created_at) VALUES ('m', 't1', 'PODCAST', 't', '', '')`)
	assert.Error(t, err)
}

func TestStudyPlanSchema_rejectsAnUnknownSubtopicStatusAndASecondInProgress(t *testing.T) {
	// Given a topic with one subtopic in progress
	repo, db := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	seedStudyTopic(t, repo, "p1", "t2", 1, 1, studyPlanEpoch)
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", []studyplan.Subtopic{{ID: "a", TopicID: "t1", Title: "A", Status: studyplan.SubtopicInProgress}}))
	insert := `INSERT INTO study_plan_subtopics (id, topic_id, title, status, position) VALUES (?, ?, 'x', ?, ?)`

	// When an unknown status or a second in-progress subtopic is written, Then both are refused
	_, err := db.Exec(insert, "b", "t1", "PAUSED", 1)
	assert.Error(t, err)
	_, err = db.Exec(insert, "c", "t1", "IN_PROGRESS", 2)
	assert.Error(t, err)

	// And another topic can have its own subtopic in progress
	_, err = db.Exec(insert, "d", "t2", "IN_PROGRESS", 0)
	assert.NoError(t, err)
}

func TestOpen_migratesTheDoneFlagOfSubtopicsToAStatus(t *testing.T) {
	// Given a database from before spec 8.3: subtopics stored with a done flag
	path := filepath.Join(t.TempDir(), "athena.db")
	first, err := Open(path)
	require.NoError(t, err)
	_, err = first.Exec(`
		DROP INDEX idx_study_plan_subtopics_in_progress;
		DROP TABLE study_plan_subtopics;
		CREATE TABLE study_plan_subtopics (
			id       TEXT PRIMARY KEY,
			topic_id TEXT NOT NULL REFERENCES study_plan_topics(id) ON DELETE CASCADE,
			title    TEXT NOT NULL,
			done     INTEGER NOT NULL,
			position INTEGER NOT NULL,
			UNIQUE (topic_id, position)
		);
		INSERT INTO study_plans (id, year, created_at) VALUES ('p1', 2026, '2026-01-01T00:00:00.000000000Z');
		INSERT INTO study_plan_topics (id, plan_id, title, start_month, end_month, status, created_at) VALUES ('t1', 'p1', 'K8s', 1, 2, 'IN_PROGRESS', '2026-01-01T00:00:00.000000000Z');
		INSERT INTO study_plan_subtopics (id, topic_id, title, done, position) VALUES ('a', 't1', 'Pods', 1, 0), ('b', 't1', 'Helm', 0, 1);
	`)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	// When opening it again
	db, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	// Then done subtopics are DONE, the rest PENDING, none in progress, and the flag is gone
	got, err := NewStudyPlanRepository(db).GetTopic(context.Background(), "t1")
	require.NoError(t, err)
	assert.Equal(t, []studyplan.Subtopic{
		{ID: "a", TopicID: "t1", Title: "Pods", Status: studyplan.SubtopicDone, Position: 0},
		{ID: "b", TopicID: "t1", Title: "Helm", Status: studyplan.SubtopicPending, Position: 1},
	}, got.Subtopics)
	hasDone, err := hasColumn(db, "study_plan_subtopics", "done")
	require.NoError(t, err)
	assert.False(t, hasDone)
	_, err = db.Exec(`INSERT INTO study_plan_subtopics (id, topic_id, title, status, position) VALUES ('c', 't1', 'x', 'IN_PROGRESS', 2), ('d', 't1', 'y', 'IN_PROGRESS', 3)`)
	assert.Error(t, err, "the in-progress index exists after the migration")
}

func TestReset_clearsEveryStudyPlan(t *testing.T) {
	// Given a plan with a topic, a subtopic and a material
	repo, db := newTestStudyPlanRepository(t)
	ctx := context.Background()
	seedStudyPlan(t, repo, 2026, "p1")
	seedStudyTopic(t, repo, "p1", "t1", 1, 1, studyPlanEpoch)
	require.NoError(t, repo.SaveSubtopics(ctx, "t1", []studyplan.Subtopic{{ID: "s1", TopicID: "t1", Status: studyplan.SubtopicPending, Title: "x"}}))
	require.NoError(t, repo.CreateMaterial(ctx, studyplan.Material{ID: "m1", TopicID: "t1", Kind: studyplan.KindOther, Title: "x", CreatedAt: studyPlanEpoch}))

	// When local data is reset
	require.NoError(t, NewResetter(db).Reset(ctx, domainreset.ScopeContent))

	// Then no study plan row is left
	for _, table := range []string{"study_plans", "study_plan_topics", "study_plan_subtopics", "study_plan_materials"} {
		assert.Equal(t, 0, countStudyPlanRows(t, db, table), table)
	}
}
