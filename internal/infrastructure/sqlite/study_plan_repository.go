package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/santaniello/athena/internal/domain/studyplan"
)

// StudyPlanRepository is the SQLite-backed implementation of
// studyplan.Repository.
type StudyPlanRepository struct {
	db *sql.DB
}

// NewStudyPlanRepository creates a StudyPlanRepository backed by db. db must
// already have its migrations applied (see Open).
func NewStudyPlanRepository(db *sql.DB) *StudyPlanRepository {
	return &StudyPlanRepository{db: db}
}

// GetPlan returns the plan of the year with its topics, subtopics and
// materials, or studyplan.ErrPlanNotFound.
func (r *StudyPlanRepository) GetPlan(ctx context.Context, year int) (studyplan.Plan, error) {
	var (
		plan      studyplan.Plan
		createdAt string
	)
	err := execer(ctx, r.db).QueryRowContext(ctx,
		`SELECT id, year, created_at FROM study_plans WHERE year = ?`, year,
	).Scan(&plan.ID, &plan.Year, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return studyplan.Plan{}, studyplan.ErrPlanNotFound
	}
	if err != nil {
		return studyplan.Plan{}, fmt.Errorf("sqlite: reading study plan: %w", err)
	}
	if plan.CreatedAt, err = parseChallengeTime(createdAt); err != nil {
		return studyplan.Plan{}, fmt.Errorf("sqlite: reading study plan %d: %w", year, err)
	}
	if plan.Topics, err = r.queryTopics(ctx, `WHERE plan_id = ?`, plan.ID); err != nil {
		return studyplan.Plan{}, err
	}
	return plan, nil
}

// CreatePlan stores an empty plan, or returns studyplan.ErrPlanExists.
func (r *StudyPlanRepository) CreatePlan(ctx context.Context, plan studyplan.Plan) error {
	_, err := execer(ctx, r.db).ExecContext(ctx,
		`INSERT INTO study_plans (id, year, created_at) VALUES (?, ?, ?)`,
		plan.ID, plan.Year, formatChallengeTime(plan.CreatedAt),
	)
	if isUniqueViolation(err, "study_plans.year") {
		return studyplan.ErrPlanExists
	}
	if err != nil {
		return fmt.Errorf("sqlite: creating study plan: %w", err)
	}
	return nil
}

// DeletePlan removes the plan of the year; its topics, subtopics and
// materials go through ON DELETE CASCADE.
func (r *StudyPlanRepository) DeletePlan(ctx context.Context, year int) error {
	return r.deleteOne(ctx, `DELETE FROM study_plans WHERE year = ?`, year, studyplan.ErrPlanNotFound, "study plan")
}

// GetTopic returns the topic with its subtopics and materials, or
// studyplan.ErrTopicNotFound.
func (r *StudyPlanRepository) GetTopic(ctx context.Context, id string) (studyplan.Topic, error) {
	topics, err := r.queryTopics(ctx, `WHERE id = ?`, id)
	if err != nil {
		return studyplan.Topic{}, err
	}
	if len(topics) == 0 {
		return studyplan.Topic{}, studyplan.ErrTopicNotFound
	}
	return topics[0], nil
}

// CreateTopic stores a topic without subtopics or materials.
func (r *StudyPlanRepository) CreateTopic(ctx context.Context, t studyplan.Topic) error {
	_, err := execer(ctx, r.db).ExecContext(ctx,
		`INSERT INTO study_plan_topics (id, plan_id, title, start_month, end_month, status, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.PlanID, t.Title, t.StartMonth, t.EndMonth, string(t.Status), formatChallengeTime(t.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("sqlite: creating study plan topic: %w", err)
	}
	return nil
}

// UpdateTopic replaces the title, months and status of the topic.
func (r *StudyPlanRepository) UpdateTopic(ctx context.Context, t studyplan.Topic) error {
	result, err := execer(ctx, r.db).ExecContext(ctx,
		`UPDATE study_plan_topics SET title = ?, start_month = ?, end_month = ?, status = ? WHERE id = ?`,
		t.Title, t.StartMonth, t.EndMonth, string(t.Status), t.ID,
	)
	if err != nil {
		return fmt.Errorf("sqlite: updating study plan topic: %w", err)
	}
	return requireOneRow(result, studyplan.ErrTopicNotFound, "study plan topic")
}

// DeleteTopic removes the topic; its subtopics and materials cascade.
func (r *StudyPlanRepository) DeleteTopic(ctx context.Context, id string) error {
	return r.deleteOne(ctx, `DELETE FROM study_plan_topics WHERE id = ?`, id, studyplan.ErrTopicNotFound, "study plan topic")
}

// SaveSubtopics replaces every subtopic of the topic in one transaction.
func (r *StudyPlanRepository) SaveSubtopics(ctx context.Context, topicID string, subs []studyplan.Subtopic) error {
	err := withTx(ctx, r.db, func(tx sqlExecer) error {
		if err := requireTopic(ctx, tx, topicID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM study_plan_subtopics WHERE topic_id = ?`, topicID); err != nil {
			return err
		}
		for _, s := range subs {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO study_plan_subtopics (id, topic_id, title, status, position) VALUES (?, ?, ?, ?, ?)`,
				s.ID, topicID, s.Title, s.Status, s.Position,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, studyplan.ErrTopicNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("sqlite: saving study plan subtopics: %w", err)
	}
	return nil
}

// CreateMaterial stores a material, or returns studyplan.ErrTopicNotFound.
func (r *StudyPlanRepository) CreateMaterial(ctx context.Context, m studyplan.Material) error {
	err := withTx(ctx, r.db, func(tx sqlExecer) error {
		if err := requireTopic(ctx, tx, m.TopicID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO study_plan_materials (id, topic_id, kind, title, url, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			m.ID, m.TopicID, string(m.Kind), m.Title, m.URL, formatChallengeTime(m.CreatedAt),
		)
		return err
	})
	if errors.Is(err, studyplan.ErrTopicNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("sqlite: creating study plan material: %w", err)
	}
	return nil
}

// UpdateMaterial replaces the kind, title and URL of the material.
func (r *StudyPlanRepository) UpdateMaterial(ctx context.Context, m studyplan.Material) error {
	result, err := execer(ctx, r.db).ExecContext(ctx,
		`UPDATE study_plan_materials SET kind = ?, title = ?, url = ? WHERE id = ?`,
		string(m.Kind), m.Title, m.URL, m.ID,
	)
	if err != nil {
		return fmt.Errorf("sqlite: updating study plan material: %w", err)
	}
	return requireOneRow(result, studyplan.ErrMaterialNotFound, "study plan material")
}

// DeleteMaterial removes the material.
func (r *StudyPlanRepository) DeleteMaterial(ctx context.Context, id string) error {
	return r.deleteOne(ctx, `DELETE FROM study_plan_materials WHERE id = ?`, id, studyplan.ErrMaterialNotFound, "study plan material")
}

// queryTopics reads the topics matching where, each with its subtopics by
// position and its materials by creation.
func (r *StudyPlanRepository) queryTopics(ctx context.Context, where string, arg any) ([]studyplan.Topic, error) {
	topics, err := r.scanTopics(ctx, where, arg)
	if err != nil {
		return nil, err
	}
	// The children are read after the topic rows are closed: the pool may
	// hold a single connection.
	for i := range topics {
		if topics[i].Subtopics, err = r.querySubtopics(ctx, topics[i].ID); err != nil {
			return nil, err
		}
		if topics[i].Materials, err = r.queryMaterials(ctx, topics[i].ID); err != nil {
			return nil, err
		}
	}
	return topics, nil
}

func (r *StudyPlanRepository) scanTopics(ctx context.Context, where string, arg any) ([]studyplan.Topic, error) {
	rows, err := execer(ctx, r.db).QueryContext(ctx,
		`SELECT id, plan_id, title, start_month, end_month, status, created_at FROM study_plan_topics `+where+` ORDER BY created_at, id`, arg)
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing study plan topics: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var topics []studyplan.Topic
	for rows.Next() {
		var (
			t         studyplan.Topic
			status    string
			createdAt string
		)
		if err := rows.Scan(&t.ID, &t.PlanID, &t.Title, &t.StartMonth, &t.EndMonth, &status, &createdAt); err != nil {
			return nil, fmt.Errorf("sqlite: reading study plan topic: %w", err)
		}
		t.Status = studyplan.Status(status)
		if t.CreatedAt, err = parseChallengeTime(createdAt); err != nil {
			return nil, fmt.Errorf("sqlite: reading study plan topic %q: %w", t.ID, err)
		}
		topics = append(topics, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: listing study plan topics: %w", err)
	}
	return topics, nil
}

func (r *StudyPlanRepository) querySubtopics(ctx context.Context, topicID string) ([]studyplan.Subtopic, error) {
	rows, err := execer(ctx, r.db).QueryContext(ctx,
		`SELECT id, topic_id, title, status, position FROM study_plan_subtopics WHERE topic_id = ? ORDER BY position`, topicID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing study plan subtopics: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var subs []studyplan.Subtopic
	for rows.Next() {
		var s studyplan.Subtopic
		if err := rows.Scan(&s.ID, &s.TopicID, &s.Title, &s.Status, &s.Position); err != nil {
			return nil, fmt.Errorf("sqlite: reading study plan subtopic: %w", err)
		}
		subs = append(subs, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: listing study plan subtopics: %w", err)
	}
	return subs, nil
}

func (r *StudyPlanRepository) queryMaterials(ctx context.Context, topicID string) ([]studyplan.Material, error) {
	rows, err := execer(ctx, r.db).QueryContext(ctx,
		`SELECT id, topic_id, kind, title, url, created_at FROM study_plan_materials WHERE topic_id = ? ORDER BY created_at, id`, topicID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing study plan materials: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var materials []studyplan.Material
	for rows.Next() {
		var (
			m         studyplan.Material
			kind      string
			createdAt string
		)
		if err := rows.Scan(&m.ID, &m.TopicID, &kind, &m.Title, &m.URL, &createdAt); err != nil {
			return nil, fmt.Errorf("sqlite: reading study plan material: %w", err)
		}
		m.Kind = studyplan.MaterialKind(kind)
		if m.CreatedAt, err = parseChallengeTime(createdAt); err != nil {
			return nil, fmt.Errorf("sqlite: reading study plan material %q: %w", m.ID, err)
		}
		materials = append(materials, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: listing study plan materials: %w", err)
	}
	return materials, nil
}

func (r *StudyPlanRepository) deleteOne(ctx context.Context, query string, arg any, notFound error, what string) error {
	result, err := execer(ctx, r.db).ExecContext(ctx, query, arg)
	if err != nil {
		return fmt.Errorf("sqlite: deleting %s: %w", what, err)
	}
	return requireOneRow(result, notFound, what)
}

func requireOneRow(result sql.Result, notFound error, what string) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: counting changed %s rows: %w", what, err)
	}
	if affected == 0 {
		return notFound
	}
	return nil
}

func requireTopic(ctx context.Context, tx sqlExecer, topicID string) error {
	var exists int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM study_plan_topics WHERE id = ?`, topicID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return studyplan.ErrTopicNotFound
	}
	return err
}
