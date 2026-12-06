// Package studyplan implements the use cases of the yearly study plan. See
// specs/phases/phase-08-study-plan/01-plan-domain-and-persistence.md.
package studyplan

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	domain "github.com/santaniello/athena/internal/domain/studyplan"
)

// TopicInput is what the user sets on a topic.
type TopicInput struct {
	Title      string
	StartMonth int
	EndMonth   int
	Status     domain.Status
}

// MaterialInput is what the user sets on a material.
type MaterialInput struct {
	Kind  domain.MaterialKind
	Title string
	URL   string
}

// TopicView is a topic with the values derived on read. Current is its
// in-progress subtopic, nil when it has none.
type TopicView struct {
	Topic   domain.Topic
	Overdue bool
	Done    int
	Total   int
	Current *domain.Subtopic
}

// PlanView is the plan of a year as the screen shows it.
type PlanView struct {
	ID     string
	Year   int
	Topics []TopicView
}

// Service implements the study plan use cases.
type Service struct {
	repo  domain.Repository
	now   func() time.Time
	newID func() string
	// checklist serializes the read-change-save of every checklist change:
	// Wails runs each binding call on its own goroutine, so two quick checks
	// could otherwise both read the old checklist and the second save would
	// undo the first.
	checklist sync.Mutex
}

// NewService creates a Service backed by repo. Overdue is computed against the
// local clock, since months end at local midnight.
func NewService(repo domain.Repository) *Service {
	return &Service{repo: repo, now: time.Now, newID: uuid.NewString}
}

// GetPlan returns the plan of the year with its topics sorted and their
// overdue flag and checklist progress derived. found is false when the year
// has no plan.
func (s *Service) GetPlan(ctx context.Context, year int) (view PlanView, found bool, err error) {
	plan, err := s.repo.GetPlan(ctx, year)
	if errors.Is(err, domain.ErrPlanNotFound) {
		return PlanView{}, false, nil
	}
	if err != nil {
		return PlanView{}, false, fmt.Errorf("studyplan: reading plan: %w", err)
	}
	domain.SortTopics(plan.Topics)
	today := s.now()
	view = PlanView{ID: plan.ID, Year: plan.Year, Topics: make([]TopicView, len(plan.Topics))}
	for i, topic := range plan.Topics {
		done, total := domain.Progress(topic)
		view.Topics[i] = TopicView{Topic: topic, Overdue: domain.IsOverdue(topic, plan.Year, today), Done: done, Total: total}
		if current, ok := domain.CurrentSubtopic(topic); ok {
			view.Topics[i].Current = &current
		}
	}
	return view, true, nil
}

// CreatePlan creates the empty plan of the year, or returns
// domain.ErrPlanExists.
func (s *Service) CreatePlan(ctx context.Context, year int) error {
	plan := domain.Plan{ID: s.newID(), Year: year, CreatedAt: s.now().UTC()}
	if err := s.repo.CreatePlan(ctx, plan); err != nil {
		return fmt.Errorf("studyplan: creating plan: %w", err)
	}
	return nil
}

// DeletePlan deletes the plan of the year with everything in it, or returns
// domain.ErrPlanNotFound.
func (s *Service) DeletePlan(ctx context.Context, year int) error {
	if err := s.repo.DeletePlan(ctx, year); err != nil {
		return fmt.Errorf("studyplan: deleting plan: %w", err)
	}
	return nil
}

// CreateTopic adds a topic to the plan of the year.
func (s *Service) CreateTopic(ctx context.Context, year int, in TopicInput) (domain.Topic, error) {
	plan, err := s.repo.GetPlan(ctx, year)
	if err != nil {
		return domain.Topic{}, fmt.Errorf("studyplan: reading plan: %w", err)
	}
	topic := applyTopicInput(domain.Topic{ID: s.newID(), PlanID: plan.ID, CreatedAt: s.now().UTC()}, in)
	if err := domain.ValidateTopic(topic); err != nil {
		return domain.Topic{}, err
	}
	if err := s.repo.CreateTopic(ctx, topic); err != nil {
		return domain.Topic{}, fmt.Errorf("studyplan: creating topic: %w", err)
	}
	return topic, nil
}

// UpdateTopic replaces a topic's title, months and status.
func (s *Service) UpdateTopic(ctx context.Context, topicID string, in TopicInput) error {
	topic, err := s.repo.GetTopic(ctx, topicID)
	if err != nil {
		return fmt.Errorf("studyplan: reading topic: %w", err)
	}
	topic = applyTopicInput(topic, in)
	if err := domain.ValidateTopic(topic); err != nil {
		return err
	}
	if err := s.repo.UpdateTopic(ctx, topic); err != nil {
		return fmt.Errorf("studyplan: updating topic: %w", err)
	}
	return nil
}

// DeleteTopic deletes a topic with its subtopics and materials.
func (s *Service) DeleteTopic(ctx context.Context, topicID string) error {
	if err := s.repo.DeleteTopic(ctx, topicID); err != nil {
		return fmt.Errorf("studyplan: deleting topic: %w", err)
	}
	return nil
}

// AddSubtopic appends a pending subtopic to the topic's checklist.
func (s *Service) AddSubtopic(ctx context.Context, topicID, title string) error {
	return s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		return domain.AddSubtopic(t, s.newID(), title)
	})
}

// RenameSubtopic replaces a subtopic's title.
func (s *Service) RenameSubtopic(ctx context.Context, topicID, subtopicID, title string) error {
	return s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		return domain.RenameSubtopic(t, subtopicID, title)
	})
}

// DeleteSubtopic removes a subtopic from the checklist.
func (s *Service) DeleteSubtopic(ctx context.Context, topicID, subtopicID string) error {
	return s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		return domain.RemoveSubtopic(t, subtopicID)
	})
}

// MoveSubtopic moves a subtopic one place up or down.
func (s *Service) MoveSubtopic(ctx context.Context, topicID, subtopicID string, direction domain.Direction) error {
	return s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		return domain.MoveSubtopic(t, subtopicID, direction)
	})
}

// ToggleSubtopic checks or unchecks a subtopic and reports whether to suggest
// marking the topic as done. The topic's status never changes here.
func (s *Service) ToggleSubtopic(ctx context.Context, topicID, subtopicID string) (suggestCompletion bool, err error) {
	err = s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		result, err := domain.ToggleSubtopic(t, subtopicID)
		suggestCompletion = result.SuggestCompletion
		return result.Topic, err
	})
	if err != nil {
		return false, err
	}
	return suggestCompletion, nil
}

// StartSubtopic makes a subtopic the topic's one in progress.
func (s *Service) StartSubtopic(ctx context.Context, topicID, subtopicID string) error {
	return s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		return domain.StartSubtopic(t, subtopicID)
	})
}

// StopSubtopic leaves the topic with no subtopic in progress.
func (s *Service) StopSubtopic(ctx context.Context, topicID, subtopicID string) error {
	return s.changeSubtopics(ctx, topicID, func(t domain.Topic) (domain.Topic, error) {
		return domain.StopSubtopic(t, subtopicID)
	})
}

// AddMaterial adds a material to a topic.
func (s *Service) AddMaterial(ctx context.Context, topicID string, in MaterialInput) (domain.Material, error) {
	material := applyMaterialInput(domain.Material{ID: s.newID(), TopicID: topicID, CreatedAt: s.now().UTC()}, in)
	if err := domain.ValidateMaterial(material); err != nil {
		return domain.Material{}, err
	}
	if err := s.repo.CreateMaterial(ctx, material); err != nil {
		return domain.Material{}, fmt.Errorf("studyplan: creating material: %w", err)
	}
	return material, nil
}

// UpdateMaterial replaces a material's kind, title and link.
func (s *Service) UpdateMaterial(ctx context.Context, materialID string, in MaterialInput) error {
	material := applyMaterialInput(domain.Material{ID: materialID}, in)
	if err := domain.ValidateMaterial(material); err != nil {
		return err
	}
	if err := s.repo.UpdateMaterial(ctx, material); err != nil {
		return fmt.Errorf("studyplan: updating material: %w", err)
	}
	return nil
}

// DeleteMaterial removes a material.
func (s *Service) DeleteMaterial(ctx context.Context, materialID string) error {
	if err := s.repo.DeleteMaterial(ctx, materialID); err != nil {
		return fmt.Errorf("studyplan: deleting material: %w", err)
	}
	return nil
}

// changeSubtopics reads the topic, applies a domain change to its checklist
// and saves the whole checklist, one change at a time.
func (s *Service) changeSubtopics(ctx context.Context, topicID string, change func(domain.Topic) (domain.Topic, error)) error {
	s.checklist.Lock()
	defer s.checklist.Unlock()
	topic, err := s.repo.GetTopic(ctx, topicID)
	if err != nil {
		return fmt.Errorf("studyplan: reading topic: %w", err)
	}
	changed, err := change(topic)
	if err != nil {
		return err
	}
	if err := s.repo.SaveSubtopics(ctx, topicID, changed.Subtopics); err != nil {
		return fmt.Errorf("studyplan: saving subtopics: %w", err)
	}
	return nil
}

func applyTopicInput(t domain.Topic, in TopicInput) domain.Topic {
	t.Title = strings.TrimSpace(in.Title)
	t.StartMonth, t.EndMonth, t.Status = in.StartMonth, in.EndMonth, in.Status
	return t
}

func applyMaterialInput(m domain.Material, in MaterialInput) domain.Material {
	m.Kind = in.Kind
	m.Title = strings.TrimSpace(in.Title)
	m.URL = strings.TrimSpace(in.URL)
	return m
}
