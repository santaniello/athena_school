package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	applicationstudyplan "github.com/santaniello/athena/internal/application/studyplan"
	domainstudyplan "github.com/santaniello/athena/internal/domain/studyplan"
)

// studyPlanUseCases is the study plan service behind the Study Plan screen
// (spec 8.2).
type studyPlanUseCases interface {
	GetPlan(ctx context.Context, year int) (applicationstudyplan.PlanView, bool, error)
	CreatePlan(ctx context.Context, year int) error
	DeletePlan(ctx context.Context, year int) error
	CreateTopic(ctx context.Context, year int, in applicationstudyplan.TopicInput) (domainstudyplan.Topic, error)
	UpdateTopic(ctx context.Context, topicID string, in applicationstudyplan.TopicInput) error
	DeleteTopic(ctx context.Context, topicID string) error
	AddSubtopic(ctx context.Context, topicID, title string) error
	RenameSubtopic(ctx context.Context, topicID, subtopicID, title string) error
	DeleteSubtopic(ctx context.Context, topicID, subtopicID string) error
	MoveSubtopic(ctx context.Context, topicID, subtopicID string, direction domainstudyplan.Direction) error
	ToggleSubtopic(ctx context.Context, topicID, subtopicID string) (bool, error)
	StartSubtopic(ctx context.Context, topicID, subtopicID string) error
	StopSubtopic(ctx context.Context, topicID, subtopicID string) error
	AddMaterial(ctx context.Context, topicID string, in applicationstudyplan.MaterialInput) (domainstudyplan.Material, error)
	UpdateMaterial(ctx context.Context, materialID string, in applicationstudyplan.MaterialInput) error
	DeleteMaterial(ctx context.Context, materialID string) error
}

// WithStudyPlanService wires the Study Plan screen.
func WithStudyPlanService(plans studyPlanUseCases) Option {
	return func(a *App) { a.studyPlans = plans }
}

// Stable StudyPlanError.Code values the frontend switches on.
const (
	studyPlanCodeInvalidInput = "invalid_input"
	studyPlanCodeUnavailable  = "unavailable"
	studyPlanCodeInternal     = "internal"
)

// studyPlanErrorCodes maps each 8.1 error to the code the screen shows a
// message for.
var studyPlanErrorCodes = []struct {
	err  error
	code string
}{
	{domainstudyplan.ErrPlanExists, "plan_exists"},
	{domainstudyplan.ErrPlanNotFound, "plan_not_found"},
	{domainstudyplan.ErrTopicNotFound, "topic_not_found"},
	{domainstudyplan.ErrSubtopicNotFound, "subtopic_not_found"},
	{domainstudyplan.ErrMaterialNotFound, "material_not_found"},
	{domainstudyplan.ErrEmptyTitle, "empty_title"},
	{domainstudyplan.ErrInvalidMonthRange, "invalid_month_range"},
	{domainstudyplan.ErrInvalidStatus, "invalid_status"},
	{domainstudyplan.ErrInvalidMaterialKind, "invalid_material_kind"},
	{domainstudyplan.ErrInvalidURL, "invalid_url"},
	{domainstudyplan.ErrInvalidDirection, "invalid_direction"},
}

// StudyPlanError is the error the study plan bindings return. Wails hands the
// frontend only the error's text, so Error() is this struct as JSON:
// {"code": "...", "message": "..."}.
type StudyPlanError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *StudyPlanError) Error() string {
	encoded, err := json.Marshal(e)
	if err != nil {
		return e.Code
	}
	return string(encoded)
}

// studyPlanError maps a use case error to its coded form. Anything unknown is
// logged with its detail and reported as a generic internal error.
func (a *App) studyPlanError(err error) *StudyPlanError {
	for _, known := range studyPlanErrorCodes {
		if errors.Is(err, known.err) {
			return &StudyPlanError{Code: known.code, Message: known.err.Error()}
		}
	}
	a.events().Error("study plan binding failed", "error", err)
	return &StudyPlanError{Code: studyPlanCodeInternal, Message: "something went wrong"}
}

func studyPlanUnavailable() *StudyPlanError {
	return &StudyPlanError{Code: studyPlanCodeUnavailable, Message: "the study plan is not available"}
}

// requireStudyPlanIDs checks every id is non-blank and returns them trimmed.
func requireStudyPlanIDs(ids ...string) ([]string, *StudyPlanError) {
	trimmed := make([]string, len(ids))
	for i, id := range ids {
		trimmed[i] = strings.TrimSpace(id)
		if trimmed[i] == "" {
			return nil, &StudyPlanError{Code: studyPlanCodeInvalidInput, Message: "id is required"}
		}
	}
	return trimmed, nil
}

// StudyPlanSubtopicDTO is one item of a topic's checklist, in order. Status is
// PENDING, IN_PROGRESS or DONE.
type StudyPlanSubtopicDTO struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// StudyPlanCurrentSubtopicDTO is the subtopic a topic has in progress.
type StudyPlanCurrentSubtopicDTO struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// StudyPlanMaterialDTO is a material of a topic; URL is "" when it has no link.
type StudyPlanMaterialDTO struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// StudyPlanTopicDTO is a topic of the plan with the values the backend derives
// on read: Overdue, Done/Total of its checklist and CurrentSubtopic, the one
// in progress (nil when none).
type StudyPlanTopicDTO struct {
	ID         string                 `json:"id"`
	Title      string                 `json:"title"`
	StartMonth int                    `json:"startMonth"`
	EndMonth   int                    `json:"endMonth"`
	Status     string                 `json:"status"`
	Overdue    bool                   `json:"overdue"`
	Done       int                    `json:"done"`
	Total      int                    `json:"total"`
	Subtopics  []StudyPlanSubtopicDTO `json:"subtopics"`
	Materials  []StudyPlanMaterialDTO `json:"materials"`

	CurrentSubtopic *StudyPlanCurrentSubtopicDTO `json:"currentSubtopic"`
}

// StudyPlanDTO is the plan of a year. Found is false when the year has no
// plan; its topics are already in the order the timeline shows.
type StudyPlanDTO struct {
	Found  bool                `json:"found"`
	ID     string              `json:"id"`
	Year   int                 `json:"year"`
	Topics []StudyPlanTopicDTO `json:"topics"`
}

// StudyPlanTopicInput is what the screen sets on a topic.
type StudyPlanTopicInput struct {
	Title      string `json:"title"`
	StartMonth int    `json:"startMonth"`
	EndMonth   int    `json:"endMonth"`
	Status     string `json:"status"`
}

// StudyPlanMaterialInput is what the screen sets on a material.
type StudyPlanMaterialInput struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// StudyPlanToggleResult tells the screen whether checking the subtopic
// completed the checklist of a topic not yet done (8.1 decision 7).
type StudyPlanToggleResult struct {
	SuggestCompletion bool `json:"suggestCompletion"`
}

// GetStudyPlan returns the plan of the year, or a not-found plan.
func (a *App) GetStudyPlan(year int) (StudyPlanDTO, error) {
	if a.studyPlans == nil {
		return StudyPlanDTO{}, studyPlanUnavailable()
	}
	view, found, err := a.studyPlans.GetPlan(a.ctx, year)
	if err != nil {
		return StudyPlanDTO{}, a.studyPlanError(err)
	}
	if !found {
		return StudyPlanDTO{Found: false, Year: year, Topics: []StudyPlanTopicDTO{}}, nil
	}
	result := StudyPlanDTO{Found: true, ID: view.ID, Year: view.Year, Topics: make([]StudyPlanTopicDTO, len(view.Topics))}
	for i, topic := range view.Topics {
		result.Topics[i] = toStudyPlanTopicDTO(topic)
	}
	return result, nil
}

func toStudyPlanTopicDTO(view applicationstudyplan.TopicView) StudyPlanTopicDTO {
	topic := view.Topic
	result := StudyPlanTopicDTO{
		ID: topic.ID, Title: topic.Title, StartMonth: topic.StartMonth, EndMonth: topic.EndMonth,
		Status: string(topic.Status), Overdue: view.Overdue, Done: view.Done, Total: view.Total,
		Subtopics: make([]StudyPlanSubtopicDTO, len(topic.Subtopics)),
		Materials: make([]StudyPlanMaterialDTO, len(topic.Materials)),
	}
	for i, subtopic := range topic.Subtopics {
		result.Subtopics[i] = StudyPlanSubtopicDTO{ID: subtopic.ID, Title: subtopic.Title, Status: string(subtopic.Status)}
	}
	if view.Current != nil {
		result.CurrentSubtopic = &StudyPlanCurrentSubtopicDTO{ID: view.Current.ID, Title: view.Current.Title}
	}
	for i, material := range topic.Materials {
		result.Materials[i] = StudyPlanMaterialDTO{ID: material.ID, Kind: string(material.Kind), Title: material.Title, URL: material.URL}
	}
	return result
}

// CreateStudyPlan creates the empty plan of the year.
func (a *App) CreateStudyPlan(year int) error {
	if a.studyPlans == nil {
		return studyPlanUnavailable()
	}
	ctx, done := a.beginOperation()
	defer done()
	return a.studyPlanResult(a.studyPlans.CreatePlan(ctx, year))
}

// DeleteStudyPlan deletes the plan of the year with everything in it.
func (a *App) DeleteStudyPlan(year int) error {
	if a.studyPlans == nil {
		return studyPlanUnavailable()
	}
	ctx, done := a.beginOperation()
	defer done()
	return a.studyPlanResult(a.studyPlans.DeletePlan(ctx, year))
}

// CreateStudyPlanTopic adds a topic to the plan of the year and returns its id.
func (a *App) CreateStudyPlanTopic(year int, input StudyPlanTopicInput) (string, error) {
	if a.studyPlans == nil {
		return "", studyPlanUnavailable()
	}
	ctx, done := a.beginOperation()
	defer done()
	topic, err := a.studyPlans.CreateTopic(ctx, year, toTopicInput(input))
	if err != nil {
		return "", a.studyPlanError(err)
	}
	return topic.ID, nil
}

// UpdateStudyPlanTopic replaces a topic's title, months and status.
func (a *App) UpdateStudyPlanTopic(topicID string, input StudyPlanTopicInput) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.UpdateTopic(ctx, ids[0], toTopicInput(input))
	}, topicID)
}

// DeleteStudyPlanTopic deletes a topic with its subtopics and materials.
func (a *App) DeleteStudyPlanTopic(topicID string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.DeleteTopic(ctx, ids[0])
	}, topicID)
}

// AddStudyPlanSubtopic appends a pending subtopic to the topic's checklist.
func (a *App) AddStudyPlanSubtopic(topicID, title string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.AddSubtopic(ctx, ids[0], title)
	}, topicID)
}

// RenameStudyPlanSubtopic replaces a subtopic's title.
func (a *App) RenameStudyPlanSubtopic(topicID, subtopicID, title string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.RenameSubtopic(ctx, ids[0], ids[1], title)
	}, topicID, subtopicID)
}

// DeleteStudyPlanSubtopic removes a subtopic from the checklist.
func (a *App) DeleteStudyPlanSubtopic(topicID, subtopicID string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.DeleteSubtopic(ctx, ids[0], ids[1])
	}, topicID, subtopicID)
}

// MoveStudyPlanSubtopic moves a subtopic one place UP or DOWN.
func (a *App) MoveStudyPlanSubtopic(topicID, subtopicID, direction string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.MoveSubtopic(ctx, ids[0], ids[1], domainstudyplan.Direction(direction))
	}, topicID, subtopicID)
}

// StartStudyPlanSubtopic makes a subtopic the topic's one in progress; the
// previous one goes back to pending.
func (a *App) StartStudyPlanSubtopic(topicID, subtopicID string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.StartSubtopic(ctx, ids[0], ids[1])
	}, topicID, subtopicID)
}

// StopStudyPlanSubtopic leaves the topic with no subtopic in progress.
func (a *App) StopStudyPlanSubtopic(topicID, subtopicID string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.StopSubtopic(ctx, ids[0], ids[1])
	}, topicID, subtopicID)
}

// ToggleStudyPlanSubtopic checks or unchecks a subtopic and says whether to
// suggest marking the topic as Done. The screen reads the plan again to show
// the updated topic.
func (a *App) ToggleStudyPlanSubtopic(topicID, subtopicID string) (StudyPlanToggleResult, error) {
	var result StudyPlanToggleResult
	err := a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		suggest, err := a.studyPlans.ToggleSubtopic(ctx, ids[0], ids[1])
		result.SuggestCompletion = suggest
		return err
	}, topicID, subtopicID)
	if err != nil {
		return StudyPlanToggleResult{}, err
	}
	return result, nil
}

// AddStudyPlanMaterial adds a material to a topic. The link is validated by
// the domain; an invalid one comes back as invalid_url.
func (a *App) AddStudyPlanMaterial(topicID string, input StudyPlanMaterialInput) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		_, err := a.studyPlans.AddMaterial(ctx, ids[0], toMaterialInput(input))
		return err
	}, topicID)
}

// UpdateStudyPlanMaterial replaces a material's kind, title and link.
func (a *App) UpdateStudyPlanMaterial(materialID string, input StudyPlanMaterialInput) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.UpdateMaterial(ctx, ids[0], toMaterialInput(input))
	}, materialID)
}

// DeleteStudyPlanMaterial removes a material.
func (a *App) DeleteStudyPlanMaterial(materialID string) error {
	return a.withStudyPlanIDs(func(ctx context.Context, ids []string) error {
		return a.studyPlans.DeleteMaterial(ctx, ids[0])
	}, materialID)
}

// withStudyPlanIDs checks the service is wired and the ids are not blank, then
// runs call with the trimmed ids, as an operation a backup restore can stop,
// and codes its failure.
func (a *App) withStudyPlanIDs(call func(ctx context.Context, ids []string) error, ids ...string) error {
	if a.studyPlans == nil {
		return studyPlanUnavailable()
	}
	trimmed, invalid := requireStudyPlanIDs(ids...)
	if invalid != nil {
		return invalid
	}
	ctx, done := a.beginOperation()
	defer done()
	return a.studyPlanResult(call(ctx, trimmed))
}

// studyPlanResult codes err, keeping a nil error nil (never a typed nil).
func (a *App) studyPlanResult(err error) error {
	if err != nil {
		return a.studyPlanError(err)
	}
	return nil
}

func toTopicInput(input StudyPlanTopicInput) applicationstudyplan.TopicInput {
	return applicationstudyplan.TopicInput{
		Title: input.Title, StartMonth: input.StartMonth, EndMonth: input.EndMonth,
		Status: domainstudyplan.Status(input.Status),
	}
}

func toMaterialInput(input StudyPlanMaterialInput) applicationstudyplan.MaterialInput {
	return applicationstudyplan.MaterialInput{
		Kind: domainstudyplan.MaterialKind(input.Kind), Title: input.Title, URL: input.URL,
	}
}
