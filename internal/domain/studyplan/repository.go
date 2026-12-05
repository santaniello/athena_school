package studyplan

import "context"

// Repository stores study plans, their topics, subtopics and materials.
// Deleting a plan deletes its topics; deleting a topic deletes its subtopics
// and materials.
type Repository interface {
	// GetPlan returns the plan of the year with its topics (each with its
	// subtopics by position and its materials), or ErrPlanNotFound.
	GetPlan(ctx context.Context, year int) (Plan, error)
	// CreatePlan stores an empty plan, or returns ErrPlanExists when the year
	// already has one.
	CreatePlan(ctx context.Context, plan Plan) error
	// DeletePlan removes the plan of the year and everything in it, or
	// returns ErrPlanNotFound.
	DeletePlan(ctx context.Context, year int) error
	// GetTopic returns the topic with its subtopics and materials, or
	// ErrTopicNotFound.
	GetTopic(ctx context.Context, id string) (Topic, error)
	// CreateTopic stores a topic without subtopics or materials.
	CreateTopic(ctx context.Context, topic Topic) error
	// UpdateTopic replaces the title, months and status of the topic, or
	// returns ErrTopicNotFound.
	UpdateTopic(ctx context.Context, topic Topic) error
	// DeleteTopic removes the topic with its subtopics and materials, or
	// returns ErrTopicNotFound.
	DeleteTopic(ctx context.Context, id string) error
	// SaveSubtopics replaces every subtopic of the topic with subs, atomically,
	// or returns ErrTopicNotFound.
	SaveSubtopics(ctx context.Context, topicID string, subs []Subtopic) error
	// CreateMaterial stores a material, or returns ErrTopicNotFound when its
	// topic does not exist.
	CreateMaterial(ctx context.Context, material Material) error
	// UpdateMaterial replaces the kind, title and URL of the material, or
	// returns ErrMaterialNotFound.
	UpdateMaterial(ctx context.Context, material Material) error
	// DeleteMaterial removes the material, or returns ErrMaterialNotFound.
	DeleteMaterial(ctx context.Context, id string) error
}
