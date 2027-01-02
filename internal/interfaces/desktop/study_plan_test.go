package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/opgate"
	applicationstudyplan "github.com/santaniello/athena/internal/application/studyplan"
	domainstudyplan "github.com/santaniello/athena/internal/domain/studyplan"
)

// fakeStudyPlan records the last call and answers with the configured values.
type fakeStudyPlan struct {
	view    applicationstudyplan.PlanView
	found   bool
	topic   domainstudyplan.Topic
	suggest bool
	err     error
	calls   []string
	// stopped is why the context of each call was cancelled, nil when it was not.
	stopped  []error
	year     int
	ids      []string
	title    string
	topicIn  applicationstudyplan.TopicInput
	matIn    applicationstudyplan.MaterialInput
	moveDir  domainstudyplan.Direction
	material domainstudyplan.Material
}

func (f *fakeStudyPlan) record(ctx context.Context, call string, ids ...string) {
	f.stopped = append(f.stopped, context.Cause(ctx))
	f.calls = append(f.calls, call)
	f.ids = ids
}

func (f *fakeStudyPlan) GetPlan(ctx context.Context, year int) (applicationstudyplan.PlanView, bool, error) {
	f.record(ctx, "GetPlan")
	f.year = year
	return f.view, f.found, f.err
}

func (f *fakeStudyPlan) CreatePlan(ctx context.Context, year int) error {
	f.record(ctx, "CreatePlan")
	f.year = year
	return f.err
}

func (f *fakeStudyPlan) DeletePlan(ctx context.Context, year int) error {
	f.record(ctx, "DeletePlan")
	f.year = year
	return f.err
}

func (f *fakeStudyPlan) CreateTopic(ctx context.Context, year int, in applicationstudyplan.TopicInput) (domainstudyplan.Topic, error) {
	f.record(ctx, "CreateTopic")
	f.year, f.topicIn = year, in
	return f.topic, f.err
}

func (f *fakeStudyPlan) UpdateTopic(ctx context.Context, topicID string, in applicationstudyplan.TopicInput) error {
	f.record(ctx, "UpdateTopic", topicID)
	f.topicIn = in
	return f.err
}

func (f *fakeStudyPlan) DeleteTopic(ctx context.Context, topicID string) error {
	f.record(ctx, "DeleteTopic", topicID)
	return f.err
}

func (f *fakeStudyPlan) AddSubtopic(ctx context.Context, topicID, title string) error {
	f.record(ctx, "AddSubtopic", topicID)
	f.title = title
	return f.err
}

func (f *fakeStudyPlan) RenameSubtopic(ctx context.Context, topicID, subtopicID, title string) error {
	f.record(ctx, "RenameSubtopic", topicID, subtopicID)
	f.title = title
	return f.err
}

func (f *fakeStudyPlan) DeleteSubtopic(ctx context.Context, topicID, subtopicID string) error {
	f.record(ctx, "DeleteSubtopic", topicID, subtopicID)
	return f.err
}

func (f *fakeStudyPlan) MoveSubtopic(ctx context.Context, topicID, subtopicID string, direction domainstudyplan.Direction) error {
	f.record(ctx, "MoveSubtopic", topicID, subtopicID)
	f.moveDir = direction
	return f.err
}

func (f *fakeStudyPlan) StartSubtopic(ctx context.Context, topicID, subtopicID string) error {
	f.record(ctx, "StartSubtopic", topicID, subtopicID)
	return f.err
}

func (f *fakeStudyPlan) StopSubtopic(ctx context.Context, topicID, subtopicID string) error {
	f.record(ctx, "StopSubtopic", topicID, subtopicID)
	return f.err
}

func (f *fakeStudyPlan) ToggleSubtopic(ctx context.Context, topicID, subtopicID string) (bool, error) {
	f.record(ctx, "ToggleSubtopic", topicID, subtopicID)
	return f.suggest, f.err
}

func (f *fakeStudyPlan) AddMaterial(ctx context.Context, topicID string, in applicationstudyplan.MaterialInput) (domainstudyplan.Material, error) {
	f.record(ctx, "AddMaterial", topicID)
	f.matIn = in
	return f.material, f.err
}

func (f *fakeStudyPlan) UpdateMaterial(ctx context.Context, materialID string, in applicationstudyplan.MaterialInput) error {
	f.record(ctx, "UpdateMaterial", materialID)
	f.matIn = in
	return f.err
}

func (f *fakeStudyPlan) DeleteMaterial(ctx context.Context, materialID string) error {
	f.record(ctx, "DeleteMaterial", materialID)
	return f.err
}

func newStudyPlanApp(plans studyPlanUseCases) *App {
	app := &App{ctx: context.Background()}
	WithStudyPlanService(plans)(app)
	return app
}

// studyPlanCode decodes the coded error a binding returned.
func studyPlanCode(t *testing.T, err error) string {
	t.Helper()
	require.Error(t, err)
	var coded StudyPlanError
	require.NoError(t, json.Unmarshal([]byte(err.Error()), &coded))
	assert.NotEmpty(t, coded.Message)
	return coded.Code
}

func TestGetStudyPlan_returnsTheYearsPlanWithDerivedValues(t *testing.T) {
	// Given the 2026 plan with an overdue topic holding a checklist and a material
	plans := &fakeStudyPlan{found: true, view: applicationstudyplan.PlanView{
		ID: "p1", Year: 2026,
		Topics: []applicationstudyplan.TopicView{{
			Topic: domainstudyplan.Topic{
				ID: "t1", Title: "Kubernetes", StartMonth: 2, EndMonth: 4, Status: domainstudyplan.StatusInProgress,
				Subtopics: []domainstudyplan.Subtopic{
					{ID: "s1", Title: "Pods", Status: domainstudyplan.SubtopicDone},
					{ID: "s2", Title: "Helm", Status: domainstudyplan.SubtopicInProgress},
				},
				Materials: []domainstudyplan.Material{{ID: "m1", Kind: domainstudyplan.KindBook, Title: "DDIA", URL: "https://x.dev"}},
			},
			Overdue: true, Done: 1, Total: 2,
			Current: &domainstudyplan.Subtopic{ID: "s2", Title: "Helm", Status: domainstudyplan.SubtopicInProgress},
		}, {
			Topic: domainstudyplan.Topic{ID: "t2", Title: "Go", StartMonth: 8, EndMonth: 9, Status: domainstudyplan.StatusNotStarted},
		}},
	}}
	app := newStudyPlanApp(plans)

	// When the screen reads 2026
	result, err := app.GetStudyPlan(2026)

	// Then it gets the plan as the service derived it
	require.NoError(t, err)
	assert.Equal(t, 2026, plans.year)
	assert.Equal(t, StudyPlanDTO{
		Found: true, ID: "p1", Year: 2026,
		Topics: []StudyPlanTopicDTO{{
			ID: "t1", Title: "Kubernetes", StartMonth: 2, EndMonth: 4, Status: "IN_PROGRESS",
			Overdue: true, Done: 1, Total: 2,
			Subtopics:       []StudyPlanSubtopicDTO{{ID: "s1", Title: "Pods", Status: "DONE"}, {ID: "s2", Title: "Helm", Status: "IN_PROGRESS"}},
			Materials:       []StudyPlanMaterialDTO{{ID: "m1", Kind: "BOOK", Title: "DDIA", URL: "https://x.dev"}},
			CurrentSubtopic: &StudyPlanCurrentSubtopicDTO{ID: "s2", Title: "Helm"},
		}, {
			ID: "t2", Title: "Go", StartMonth: 8, EndMonth: 9, Status: "NOT_STARTED",
			Subtopics: []StudyPlanSubtopicDTO{}, Materials: []StudyPlanMaterialDTO{},
		}},
	}, result)
}

func TestGetStudyPlan_aYearWithoutAPlanIsNotFound(t *testing.T) {
	// Given no plan for 2028
	app := newStudyPlanApp(&fakeStudyPlan{found: false})

	// When it is read
	result, err := app.GetStudyPlan(2028)

	// Then the screen gets an empty, not-found plan of that year
	require.NoError(t, err)
	assert.Equal(t, StudyPlanDTO{Found: false, Year: 2028, Topics: []StudyPlanTopicDTO{}}, result)
}

func TestCreateAndDeleteStudyPlan_passTheYear(t *testing.T) {
	// Given the service
	plans := &fakeStudyPlan{}
	app := newStudyPlanApp(plans)

	// When a plan is created and deleted, Then each call reaches the service with its year
	require.NoError(t, app.CreateStudyPlan(2028))
	assert.Equal(t, 2028, plans.year)
	require.NoError(t, app.DeleteStudyPlan(2027))
	assert.Equal(t, 2027, plans.year)
	assert.Equal(t, []string{"CreatePlan", "DeletePlan"}, plans.calls)
}

func TestCreateStudyPlanTopic_returnsTheNewTopicID(t *testing.T) {
	// Given the service creates topic t9
	plans := &fakeStudyPlan{topic: domainstudyplan.Topic{ID: "t9"}}
	app := newStudyPlanApp(plans)

	// When a topic is created in 2026
	id, err := app.CreateStudyPlanTopic(2026, StudyPlanTopicInput{Title: "Go", StartMonth: 8, EndMonth: 10, Status: "NOT_STARTED"})

	// Then its input reaches the service and its id comes back
	require.NoError(t, err)
	assert.Equal(t, "t9", id)
	assert.Equal(t, 2026, plans.year)
	assert.Equal(t, applicationstudyplan.TopicInput{Title: "Go", StartMonth: 8, EndMonth: 10, Status: domainstudyplan.StatusNotStarted}, plans.topicIn)
}

func TestUpdateAndDeleteStudyPlanTopic(t *testing.T) {
	// Given the service
	plans := &fakeStudyPlan{}
	app := newStudyPlanApp(plans)

	// When a topic is set to Done
	require.NoError(t, app.UpdateStudyPlanTopic("t1", StudyPlanTopicInput{Title: "K8s", StartMonth: 2, EndMonth: 4, Status: "DONE"}))

	// Then the service gets the topic and its new values
	assert.Equal(t, []string{"t1"}, plans.ids)
	assert.Equal(t, applicationstudyplan.TopicInput{Title: "K8s", StartMonth: 2, EndMonth: 4, Status: domainstudyplan.StatusDone}, plans.topicIn)

	// When it is deleted, Then the service deletes that topic
	require.NoError(t, app.DeleteStudyPlanTopic("t1"))
	assert.Equal(t, "DeleteTopic", plans.calls[1])
	assert.Equal(t, []string{"t1"}, plans.ids)
}

func TestStudyPlanSubtopicBindings_reachTheService(t *testing.T) {
	// Given the service
	plans := &fakeStudyPlan{}
	app := newStudyPlanApp(plans)

	// When each checklist change is made, Then it reaches the service with its ids
	require.NoError(t, app.AddStudyPlanSubtopic("t1", "Cache"))
	assert.Equal(t, []string{"t1"}, plans.ids)
	assert.Equal(t, "Cache", plans.title)

	require.NoError(t, app.RenameStudyPlanSubtopic("t1", "s1", "Caching"))
	assert.Equal(t, []string{"t1", "s1"}, plans.ids)
	assert.Equal(t, "Caching", plans.title)

	require.NoError(t, app.MoveStudyPlanSubtopic("t1", "s2", "UP"))
	assert.Equal(t, []string{"t1", "s2"}, plans.ids)
	assert.Equal(t, domainstudyplan.DirectionUp, plans.moveDir)

	require.NoError(t, app.DeleteStudyPlanSubtopic("t1", "s3"))
	assert.Equal(t, []string{"t1", "s3"}, plans.ids)

	require.NoError(t, app.StartStudyPlanSubtopic("t1", "s4"))
	assert.Equal(t, []string{"t1", "s4"}, plans.ids)

	require.NoError(t, app.StopStudyPlanSubtopic("t1", "s5"))
	assert.Equal(t, []string{"t1", "s5"}, plans.ids)

	assert.Equal(t, []string{"AddSubtopic", "RenameSubtopic", "MoveSubtopic", "DeleteSubtopic", "StartSubtopic", "StopSubtopic"}, plans.calls)
}

func TestToggleStudyPlanSubtopic_returnsTheCompletionSuggestion(t *testing.T) {
	// Given a toggle that completes the checklist
	plans := &fakeStudyPlan{suggest: true}
	app := newStudyPlanApp(plans)

	// When the subtopic is checked
	result, err := app.ToggleStudyPlanSubtopic("t1", "s2")

	// Then the screen is told to suggest completion
	require.NoError(t, err)
	assert.Equal(t, StudyPlanToggleResult{SuggestCompletion: true}, result)
	assert.Equal(t, []string{"t1", "s2"}, plans.ids)
}

func TestStudyPlanMaterialBindings_reachTheService(t *testing.T) {
	// Given the service
	plans := &fakeStudyPlan{}
	app := newStudyPlanApp(plans)
	input := StudyPlanMaterialInput{Kind: "BOOK", Title: "DDIA", URL: "https://x.dev"}
	want := applicationstudyplan.MaterialInput{Kind: domainstudyplan.KindBook, Title: "DDIA", URL: "https://x.dev"}

	// When a material is added, updated and deleted, Then each reaches the service
	require.NoError(t, app.AddStudyPlanMaterial("t1", input))
	assert.Equal(t, []string{"t1"}, plans.ids)
	assert.Equal(t, want, plans.matIn)

	require.NoError(t, app.UpdateStudyPlanMaterial("m1", input))
	assert.Equal(t, []string{"m1"}, plans.ids)
	assert.Equal(t, want, plans.matIn)

	require.NoError(t, app.DeleteStudyPlanMaterial("m1"))
	assert.Equal(t, []string{"m1"}, plans.ids)
	assert.Equal(t, []string{"AddMaterial", "UpdateMaterial", "DeleteMaterial"}, plans.calls)
}

func TestStudyPlanBindings_rejectBlankIDsBeforeTheService(t *testing.T) {
	// Given the service
	plans := &fakeStudyPlan{}
	app := newStudyPlanApp(plans)
	_, toggleErr := app.ToggleStudyPlanSubtopic("t1", " ")

	// When a binding gets a blank id, Then it answers invalid_input and nothing is called
	for _, err := range []error{
		app.UpdateStudyPlanTopic(" ", StudyPlanTopicInput{}),
		app.DeleteStudyPlanTopic(""),
		app.AddStudyPlanSubtopic("", "x"),
		app.RenameStudyPlanSubtopic("t1", "", "x"),
		app.DeleteStudyPlanSubtopic("", "s1"),
		app.MoveStudyPlanSubtopic("t1", "", "UP"),
		app.StartStudyPlanSubtopic("", "s1"),
		app.StopStudyPlanSubtopic("t1", " "),
		toggleErr,
		app.AddStudyPlanMaterial("", StudyPlanMaterialInput{}),
		app.UpdateStudyPlanMaterial("", StudyPlanMaterialInput{}),
		app.DeleteStudyPlanMaterial(" "),
	} {
		assert.Equal(t, "invalid_input", studyPlanCode(t, err))
	}
	assert.Empty(t, plans.calls)
}

func TestStudyPlanBindings_codeTheServiceErrors(t *testing.T) {
	cases := map[error]string{
		domainstudyplan.ErrPlanExists:          "plan_exists",
		domainstudyplan.ErrPlanNotFound:        "plan_not_found",
		domainstudyplan.ErrTopicNotFound:       "topic_not_found",
		domainstudyplan.ErrSubtopicNotFound:    "subtopic_not_found",
		domainstudyplan.ErrMaterialNotFound:    "material_not_found",
		domainstudyplan.ErrEmptyTitle:          "empty_title",
		domainstudyplan.ErrInvalidMonthRange:   "invalid_month_range",
		domainstudyplan.ErrInvalidStatus:       "invalid_status",
		domainstudyplan.ErrInvalidMaterialKind: "invalid_material_kind",
		domainstudyplan.ErrInvalidURL:          "invalid_url",
		domainstudyplan.ErrInvalidDirection:    "invalid_direction",
		errors.New("disk on fire"):             "internal",
	}
	for cause, code := range cases {
		// Given a service failing with the cause, wrapped as the service does
		app := newStudyPlanApp(&fakeStudyPlan{err: errors.Join(errors.New("studyplan: op"), cause)})

		// When a binding is called, Then the screen gets the cause's code
		assert.Equal(t, code, studyPlanCode(t, app.CreateStudyPlan(2026)), cause.Error())
	}
}

func TestStudyPlanBindings_everyBindingCodesItsFailure(t *testing.T) {
	// Given a service whose every call fails with an invalid link
	app := newStudyPlanApp(&fakeStudyPlan{err: domainstudyplan.ErrInvalidURL})
	_, getErr := app.GetStudyPlan(2026)
	_, createTopicErr := app.CreateStudyPlanTopic(2026, StudyPlanTopicInput{})
	_, toggleErr := app.ToggleStudyPlanSubtopic("t1", "s1")

	// When each binding is called, Then each answers with the coded error
	for _, err := range []error{
		getErr, createTopicErr, toggleErr,
		app.CreateStudyPlan(2026), app.DeleteStudyPlan(2026),
		app.UpdateStudyPlanTopic("t1", StudyPlanTopicInput{}), app.DeleteStudyPlanTopic("t1"),
		app.AddStudyPlanSubtopic("t1", "x"), app.RenameStudyPlanSubtopic("t1", "s1", "x"),
		app.DeleteStudyPlanSubtopic("t1", "s1"), app.MoveStudyPlanSubtopic("t1", "s1", "UP"),
		app.StartStudyPlanSubtopic("t1", "s1"), app.StopStudyPlanSubtopic("t1", "s1"),
		app.AddStudyPlanMaterial("t1", StudyPlanMaterialInput{}), app.UpdateStudyPlanMaterial("m1", StudyPlanMaterialInput{}),
		app.DeleteStudyPlanMaterial("m1"),
	} {
		assert.Equal(t, "invalid_url", studyPlanCode(t, err))
	}
}

func TestStudyPlanBindings_withoutTheServiceAreUnavailable(t *testing.T) {
	// Given an app without the study plan service
	app := &App{ctx: context.Background()}
	_, getErr := app.GetStudyPlan(2026)
	_, createTopicErr := app.CreateStudyPlanTopic(2026, StudyPlanTopicInput{})
	_, toggleErr := app.ToggleStudyPlanSubtopic("t1", "s1")

	// When each binding is called, Then each answers unavailable
	for _, err := range []error{
		getErr, createTopicErr, toggleErr,
		app.CreateStudyPlan(2026), app.DeleteStudyPlan(2026),
		app.UpdateStudyPlanTopic("t1", StudyPlanTopicInput{}), app.DeleteStudyPlanTopic("t1"),
		app.AddStudyPlanSubtopic("t1", "x"), app.RenameStudyPlanSubtopic("t1", "s1", "x"),
		app.DeleteStudyPlanSubtopic("t1", "s1"), app.MoveStudyPlanSubtopic("t1", "s1", "UP"),
		app.StartStudyPlanSubtopic("t1", "s1"), app.StopStudyPlanSubtopic("t1", "s1"),
		app.AddStudyPlanMaterial("t1", StudyPlanMaterialInput{}), app.UpdateStudyPlanMaterial("m1", StudyPlanMaterialInput{}),
		app.DeleteStudyPlanMaterial("m1"),
	} {
		assert.Equal(t, "unavailable", studyPlanCode(t, err))
	}
}

// studyPlanWrites calls every binding that changes the study plan.
func studyPlanWrites(app *App) map[string]func() error {
	return map[string]func() error{
		"CreatePlan":     func() error { return app.CreateStudyPlan(2026) },
		"DeletePlan":     func() error { return app.DeleteStudyPlan(2026) },
		"CreateTopic":    func() error { _, err := app.CreateStudyPlanTopic(2026, StudyPlanTopicInput{}); return err },
		"UpdateTopic":    func() error { return app.UpdateStudyPlanTopic("t1", StudyPlanTopicInput{}) },
		"DeleteTopic":    func() error { return app.DeleteStudyPlanTopic("t1") },
		"AddSubtopic":    func() error { return app.AddStudyPlanSubtopic("t1", "Pods") },
		"RenameSubtopic": func() error { return app.RenameStudyPlanSubtopic("t1", "s1", "Pods") },
		"DeleteSubtopic": func() error { return app.DeleteStudyPlanSubtopic("t1", "s1") },
		"MoveSubtopic":   func() error { return app.MoveStudyPlanSubtopic("t1", "s1", "UP") },
		"StartSubtopic":  func() error { return app.StartStudyPlanSubtopic("t1", "s1") },
		"StopSubtopic":   func() error { return app.StopStudyPlanSubtopic("t1", "s1") },
		"ToggleSubtopic": func() error { _, err := app.ToggleStudyPlanSubtopic("t1", "s1"); return err },
		"AddMaterial":    func() error { return app.AddStudyPlanMaterial("t1", StudyPlanMaterialInput{}) },
		"UpdateMaterial": func() error { return app.UpdateStudyPlanMaterial("m1", StudyPlanMaterialInput{}) },
		"DeleteMaterial": func() error { return app.DeleteStudyPlanMaterial("m1") },
	}
}

func TestStudyPlanWrites_runThroughTheOperationGate(t *testing.T) {
	for name := range studyPlanWrites(nil) {
		t.Run(name, func(t *testing.T) {
			// Given a gate suspended by a backup restore
			gate := opgate.New()
			resume, err := gate.SuspendOperations(context.Background())
			require.NoError(t, err)
			fake := &fakeStudyPlan{}
			app := NewApp(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, WithStudyPlanService(fake), WithOperationGate(gate))
			app.ctx = context.Background()
			write := studyPlanWrites(app)[name]

			// When the binding is called during the restore and after it
			require.NoError(t, write())
			resume()
			require.NoError(t, write())

			// Then only the call made during the restore was stopped
			require.Equal(t, []string{name, name}, fake.calls)
			require.ErrorIs(t, fake.stopped[0], opgate.ErrSuspended)
			require.NoError(t, fake.stopped[1])

			// And the finished one does not hold the next restore
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, err = gate.SuspendOperations(ctx)
			assert.NoError(t, err)
		})
	}
}
