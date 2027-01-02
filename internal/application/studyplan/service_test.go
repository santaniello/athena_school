package studyplan

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	domain "github.com/santaniello/athena/internal/domain/studyplan"
	"github.com/santaniello/athena/internal/domain/studyplan/mocks"
)

var (
	fixedNow = time.Date(2026, time.May, 10, 9, 0, 0, 0, time.Local)
	errBoom  = errors.New("errBoom")
)

func newService(t *testing.T) (*Service, *mocks.MockRepository) {
	t.Helper()
	repo := mocks.NewMockRepository(t)
	service := NewService(repo)
	service.now = func() time.Time { return fixedNow }
	service.newID = func() string { return "new-id" }
	return service, repo
}

func storedTopic() domain.Topic {
	return domain.Topic{
		ID: "t1", PlanID: "p1", Title: "Kubernetes", StartMonth: 2, EndMonth: 4, Status: domain.StatusInProgress,
		Subtopics: []domain.Subtopic{
			{ID: "s1", TopicID: "t1", Title: "Pods", Status: domain.SubtopicDone, Position: 0},
			{ID: "s2", TopicID: "t1", Title: "Helm", Status: domain.SubtopicInProgress, Position: 1},
		},
	}
}

func TestGetPlan_derivesOverdueAndProgressAndSortsTopics(t *testing.T) {
	// Given the 2026 plan with an overdue topic and a later one, out of order
	service, repo := newService(t)
	ctx := context.Background()
	later := domain.Topic{ID: "t2", Title: "Go", StartMonth: 8, EndMonth: 10, Status: domain.StatusNotStarted}
	repo.EXPECT().GetPlan(ctx, 2026).Return(domain.Plan{ID: "p1", Year: 2026, Topics: []domain.Topic{later, storedTopic()}}, nil).Once()

	// When it is read on 2026-05-10
	view, found, err := service.GetPlan(ctx, 2026)

	// Then the topics come sorted with overdue and progress derived
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 2026, view.Year)
	require.Len(t, view.Topics, 2)
	assert.Equal(t, "t1", view.Topics[0].Topic.ID)
	assert.True(t, view.Topics[0].Overdue)
	assert.Equal(t, 1, view.Topics[0].Done)
	assert.Equal(t, 2, view.Topics[0].Total)
	require.NotNil(t, view.Topics[0].Current)
	assert.Equal(t, "s2", view.Topics[0].Current.ID)
	assert.Nil(t, view.Topics[1].Current)
	assert.Equal(t, "t2", view.Topics[1].Topic.ID)
	assert.False(t, view.Topics[1].Overdue)
}

func TestGetPlan_aYearWithoutAPlanIsNotAnError(t *testing.T) {
	// Given no plan for 2028
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetPlan(ctx, 2028).Return(domain.Plan{}, domain.ErrPlanNotFound).Once()

	// When it is read
	_, found, err := service.GetPlan(ctx, 2028)

	// Then there is simply no plan
	require.NoError(t, err)
	assert.False(t, found)
}

func TestGetPlan_wrapsOtherFailures(t *testing.T) {
	// Given a failing repository
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetPlan(ctx, 2026).Return(domain.Plan{}, errBoom).Once()

	// When the plan is read, Then the failure is kept
	_, _, err := service.GetPlan(ctx, 2026)
	assert.ErrorIs(t, err, errBoom)
}

func TestCreatePlan_storesAnEmptyPlanForTheYear(t *testing.T) {
	// Given a year without a plan
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().CreatePlan(ctx, domain.Plan{ID: "new-id", Year: 2028, CreatedAt: fixedNow.UTC()}).Return(nil).Once()

	// When its plan is created, Then it is stored
	require.NoError(t, service.CreatePlan(ctx, 2028))
}

func TestCreatePlan_keepsTheExistsError(t *testing.T) {
	// Given a year that already has a plan
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().CreatePlan(ctx, domain.Plan{ID: "new-id", Year: 2026, CreatedAt: fixedNow.UTC()}).Return(domain.ErrPlanExists).Once()

	// When it is created again, Then the conflict is reported
	assert.ErrorIs(t, service.CreatePlan(ctx, 2026), domain.ErrPlanExists)
}

func TestDeletePlan(t *testing.T) {
	// Given a plan for 2027 and none for 2030
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().DeletePlan(ctx, 2027).Return(nil).Once()
	repo.EXPECT().DeletePlan(ctx, 2030).Return(domain.ErrPlanNotFound).Once()

	// When both are deleted, Then only the missing one fails
	require.NoError(t, service.DeletePlan(ctx, 2027))
	assert.ErrorIs(t, service.DeletePlan(ctx, 2030), domain.ErrPlanNotFound)
}

func TestCreateTopic_storesAValidatedTrimmedTopicInTheYearsPlan(t *testing.T) {
	// Given the 2026 plan
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetPlan(ctx, 2026).Return(domain.Plan{ID: "p1", Year: 2026}, nil).Once()
	want := domain.Topic{ID: "new-id", PlanID: "p1", Title: "Kubernetes", StartMonth: 2, EndMonth: 4, Status: domain.StatusNotStarted, CreatedAt: fixedNow.UTC()}
	repo.EXPECT().CreateTopic(ctx, want).Return(nil).Once()

	// When a topic is created
	got, err := service.CreateTopic(ctx, 2026, TopicInput{Title: " Kubernetes ", StartMonth: 2, EndMonth: 4, Status: domain.StatusNotStarted})

	// Then it is stored and returned
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestCreateTopic_rejectsAnInvalidTopicBeforeStoring(t *testing.T) {
	// Given the 2026 plan
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetPlan(ctx, 2026).Return(domain.Plan{ID: "p1", Year: 2026}, nil).Once()

	// When a reversed range is sent, Then it is refused and nothing is stored
	_, err := service.CreateTopic(ctx, 2026, TopicInput{Title: "x", StartMonth: 5, EndMonth: 4, Status: domain.StatusNotStarted})
	assert.ErrorIs(t, err, domain.ErrInvalidMonthRange)
}

func TestCreateTopic_needsThePlan(t *testing.T) {
	// Given no plan for 2030
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetPlan(ctx, 2030).Return(domain.Plan{}, domain.ErrPlanNotFound).Once()

	// When a topic is created there, Then the plan is missing
	_, err := service.CreateTopic(ctx, 2030, TopicInput{Title: "x", StartMonth: 1, EndMonth: 1, Status: domain.StatusNotStarted})
	assert.ErrorIs(t, err, domain.ErrPlanNotFound)
}

func TestUpdateTopic_replacesTitleMonthsAndStatus(t *testing.T) {
	// Given a stored topic
	service, repo := newService(t)
	ctx := context.Background()
	stored := storedTopic()
	repo.EXPECT().GetTopic(ctx, "t1").Return(stored, nil).Once()
	want := stored
	want.Title, want.StartMonth, want.EndMonth, want.Status = "K8s", 3, 5, domain.StatusDone
	repo.EXPECT().UpdateTopic(ctx, want).Return(nil).Once()

	// When it is updated
	err := service.UpdateTopic(ctx, "t1", TopicInput{Title: "K8s ", StartMonth: 3, EndMonth: 5, Status: domain.StatusDone})

	// Then the new values are stored
	require.NoError(t, err)
}

func TestUpdateTopic_rejectsAnInvalidStatus(t *testing.T) {
	// Given a stored topic
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()

	// When an unknown status is sent, Then it is refused
	err := service.UpdateTopic(ctx, "t1", TopicInput{Title: "x", StartMonth: 1, EndMonth: 2, Status: "PAUSED"})
	assert.ErrorIs(t, err, domain.ErrInvalidStatus)
}

func TestUpdateTopic_reportsAMissingTopic(t *testing.T) {
	// Given no such topic
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "zzz").Return(domain.Topic{}, domain.ErrTopicNotFound).Once()

	// When it is updated, Then it is not found
	err := service.UpdateTopic(ctx, "zzz", TopicInput{Title: "x", StartMonth: 1, EndMonth: 1, Status: domain.StatusDone})
	assert.ErrorIs(t, err, domain.ErrTopicNotFound)
}

func TestDeleteTopic(t *testing.T) {
	// Given a stored topic
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().DeleteTopic(ctx, "t1").Return(nil).Once()
	repo.EXPECT().DeleteTopic(ctx, "zzz").Return(domain.ErrTopicNotFound).Once()

	// When it and a missing one are deleted, Then only the missing one fails
	require.NoError(t, service.DeleteTopic(ctx, "t1"))
	assert.ErrorIs(t, service.DeleteTopic(ctx, "zzz"), domain.ErrTopicNotFound)
}

func TestAddSubtopic_savesTheChecklistWithTheNewEntryLast(t *testing.T) {
	// Given a topic with two subtopics
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := storedTopic().Subtopics
	want = append(want, domain.Subtopic{ID: "new-id", TopicID: "t1", Title: "Ingress", Status: domain.SubtopicPending, Position: 2})
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When a subtopic is added, Then the whole checklist is saved
	require.NoError(t, service.AddSubtopic(ctx, "t1", "Ingress"))
}

func TestRenameSubtopic_savesTheChecklist(t *testing.T) {
	// Given a topic with two subtopics
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := storedTopic().Subtopics
	want[1].Title = "Helm charts"
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When the second is renamed, Then the checklist is saved
	require.NoError(t, service.RenameSubtopic(ctx, "t1", "s2", "Helm charts"))
}

func TestDeleteSubtopic_savesTheRepackedChecklist(t *testing.T) {
	// Given a topic with two subtopics
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := []domain.Subtopic{{ID: "s2", TopicID: "t1", Title: "Helm", Status: domain.SubtopicInProgress, Position: 0}}
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When the first is deleted, Then the other moves to position 0
	require.NoError(t, service.DeleteSubtopic(ctx, "t1", "s1"))
}

func TestMoveSubtopic_savesTheNewOrder(t *testing.T) {
	// Given a topic with two subtopics
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := []domain.Subtopic{
		{ID: "s2", TopicID: "t1", Title: "Helm", Status: domain.SubtopicInProgress, Position: 0},
		{ID: "s1", TopicID: "t1", Title: "Pods", Status: domain.SubtopicDone, Position: 1},
	}
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When the second moves up, Then the swapped order is saved
	require.NoError(t, service.MoveSubtopic(ctx, "t1", "s2", domain.DirectionUp))
}

func TestToggleSubtopic_savesAndReturnsTheSuggestion(t *testing.T) {
	// Given an in-progress topic whose last pending subtopic is s2
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := storedTopic().Subtopics
	want[1].Status = domain.SubtopicDone
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When s2 is checked
	suggest, err := service.ToggleSubtopic(ctx, "t1", "s2")

	// Then the checklist is saved and completion is suggested, status untouched
	require.NoError(t, err)
	assert.True(t, suggest)
}

func TestToggleSubtopic_concurrentChecksDoNotUndoEachOther(t *testing.T) {
	// Given a topic with two pending subtopics, stored in memory, and a first
	// save that holds on until the second check had its chance to read
	service, repo := newService(t)
	ctx := context.Background()
	var mu sync.Mutex
	stored := domain.Topic{ID: "t1", Title: "Go", StartMonth: 1, EndMonth: 2, Status: domain.StatusNotStarted,
		Subtopics: []domain.Subtopic{
			{ID: "a", TopicID: "t1", Title: "A", Status: domain.SubtopicPending, Position: 0},
			{ID: "b", TopicID: "t1", Title: "B", Status: domain.SubtopicPending, Position: 1},
		}}
	repo.EXPECT().GetTopic(ctx, "t1").RunAndReturn(func(context.Context, string) (domain.Topic, error) {
		mu.Lock()
		defer mu.Unlock()
		copied := stored
		copied.Subtopics = append([]domain.Subtopic(nil), stored.Subtopics...)
		return copied, nil
	}).Times(2)
	firstSave := make(chan struct{})
	release := make(chan struct{})
	var saves int
	// The checklist saved differs per call, so the in-memory store checks it.
	repo.EXPECT().SaveSubtopics(ctx, "t1", mock.Anything).RunAndReturn(func(_ context.Context, _ string, subtopics []domain.Subtopic) error {
		mu.Lock()
		saves++
		first := saves == 1
		mu.Unlock()
		if first {
			close(firstSave)
			<-release
		}
		mu.Lock()
		defer mu.Unlock()
		stored.Subtopics = subtopics
		return nil
	}).Times(2)

	// When a and b are checked at the same time
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := service.ToggleSubtopic(ctx, "t1", "a")
		assert.NoError(t, err)
	}()
	<-firstSave
	go func() {
		defer wg.Done()
		_, err := service.ToggleSubtopic(ctx, "t1", "b")
		assert.NoError(t, err)
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	// Then both stay checked
	assert.Equal(t, domain.SubtopicDone, stored.Subtopics[0].Status)
	assert.Equal(t, domain.SubtopicDone, stored.Subtopics[1].Status)
}

func TestSubtopicChanges_doNotSaveOnADomainError(t *testing.T) {
	// Given a stored topic
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Times(7)

	// When each change hits a domain rule, Then nothing is saved
	assert.ErrorIs(t, service.AddSubtopic(ctx, "t1", " "), domain.ErrEmptyTitle)
	assert.ErrorIs(t, service.RenameSubtopic(ctx, "t1", "zzz", "x"), domain.ErrSubtopicNotFound)
	assert.ErrorIs(t, service.DeleteSubtopic(ctx, "t1", "zzz"), domain.ErrSubtopicNotFound)
	assert.ErrorIs(t, service.MoveSubtopic(ctx, "t1", "s1", "SIDEWAYS"), domain.ErrInvalidDirection)
	_, err := service.ToggleSubtopic(ctx, "t1", "zzz")
	assert.ErrorIs(t, err, domain.ErrSubtopicNotFound)
	assert.ErrorIs(t, service.StartSubtopic(ctx, "t1", "zzz"), domain.ErrSubtopicNotFound)
	assert.ErrorIs(t, service.StopSubtopic(ctx, "t1", "zzz"), domain.ErrSubtopicNotFound)
}

func TestStartSubtopic_savesTheNewInProgressSubtopic(t *testing.T) {
	// Given a topic whose in-progress subtopic is s2
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := storedTopic().Subtopics
	want[0].Status = domain.SubtopicInProgress
	want[1].Status = domain.SubtopicPending
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When s1 is started, Then s1 replaces s2 as the one in progress
	require.NoError(t, service.StartSubtopic(ctx, "t1", "s1"))
}

func TestStopSubtopic_savesTheTopicWithNoneInProgress(t *testing.T) {
	// Given a topic whose in-progress subtopic is s2
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	want := storedTopic().Subtopics
	want[1].Status = domain.SubtopicPending
	repo.EXPECT().SaveSubtopics(ctx, "t1", want).Return(nil).Once()

	// When s2 is stopped, Then it is saved as pending
	require.NoError(t, service.StopSubtopic(ctx, "t1", "s2"))
}

func TestSubtopicChanges_reportAMissingTopicAndSaveFailures(t *testing.T) {
	// Given a missing topic and a failing save
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetTopic(ctx, "zzz").Return(domain.Topic{}, domain.ErrTopicNotFound).Once()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	unchecked := storedTopic().Subtopics
	unchecked[0].Status = domain.SubtopicPending
	repo.EXPECT().SaveSubtopics(ctx, "t1", unchecked).Return(errBoom).Once()

	// When subtopics change, Then both failures are kept
	assert.ErrorIs(t, service.AddSubtopic(ctx, "zzz", "x"), domain.ErrTopicNotFound)
	_, err := service.ToggleSubtopic(ctx, "t1", "s1")
	assert.ErrorIs(t, err, errBoom)
}

func TestAddMaterial_storesAValidatedTrimmedMaterial(t *testing.T) {
	// Given a topic
	service, repo := newService(t)
	ctx := context.Background()
	want := domain.Material{ID: "new-id", TopicID: "t1", Kind: domain.KindBook, Title: "DDIA", URL: "https://example.com", CreatedAt: fixedNow.UTC()}
	repo.EXPECT().CreateMaterial(ctx, want).Return(nil).Once()

	// When a material is added
	got, err := service.AddMaterial(ctx, "t1", MaterialInput{Kind: domain.KindBook, Title: " DDIA ", URL: " https://example.com "})

	// Then it is stored and returned
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestAddMaterial_rejectsAnUnsafeLinkBeforeStoring(t *testing.T) {
	// Given a topic
	service, _ := newService(t)

	// When a javascript: link is sent, Then it is refused and nothing is stored
	_, err := service.AddMaterial(context.Background(), "t1", MaterialInput{Kind: domain.KindArticle, Title: "x", URL: "javascript:alert(1)"})
	assert.ErrorIs(t, err, domain.ErrInvalidURL)
}

func TestUpdateMaterial(t *testing.T) {
	// Given a stored material
	service, repo := newService(t)
	ctx := context.Background()
	want := domain.Material{ID: "m1", Kind: domain.KindCourse, Title: "Course", URL: ""}
	repo.EXPECT().UpdateMaterial(ctx, want).Return(nil).Once()

	// When it is updated with valid values, Then they are stored
	require.NoError(t, service.UpdateMaterial(ctx, "m1", MaterialInput{Kind: domain.KindCourse, Title: "Course"}))

	// And an invalid kind is refused before storing
	assert.ErrorIs(t, service.UpdateMaterial(ctx, "m1", MaterialInput{Kind: "PODCAST", Title: "x"}), domain.ErrInvalidMaterialKind)
}

func TestDeleteMaterial(t *testing.T) {
	// Given a stored material and a missing one
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().DeleteMaterial(ctx, "m1").Return(nil).Once()
	repo.EXPECT().DeleteMaterial(ctx, "zzz").Return(domain.ErrMaterialNotFound).Once()

	// When both are deleted, Then only the missing one fails
	require.NoError(t, service.DeleteMaterial(ctx, "m1"))
	assert.ErrorIs(t, service.DeleteMaterial(ctx, "zzz"), domain.ErrMaterialNotFound)
}

func TestWrites_keepRepositoryFailures(t *testing.T) {
	// Given a repository whose writes fail
	service, repo := newService(t)
	ctx := context.Background()
	repo.EXPECT().GetPlan(ctx, 2026).Return(domain.Plan{ID: "p1", Year: 2026}, nil).Once()
	repo.EXPECT().CreateTopic(ctx, domain.Topic{ID: "new-id", PlanID: "p1", Title: "x", StartMonth: 1, EndMonth: 1, Status: domain.StatusNotStarted, CreatedAt: fixedNow.UTC()}).Return(errBoom).Once()
	repo.EXPECT().GetTopic(ctx, "t1").Return(storedTopic(), nil).Once()
	updated := storedTopic()
	updated.Title = "x"
	repo.EXPECT().UpdateTopic(ctx, updated).Return(errBoom).Once()
	material := domain.Material{ID: "new-id", TopicID: "t1", Kind: domain.KindOther, Title: "x", CreatedAt: fixedNow.UTC()}
	repo.EXPECT().CreateMaterial(ctx, material).Return(errBoom).Once()
	repo.EXPECT().UpdateMaterial(ctx, domain.Material{ID: "m1", Kind: domain.KindOther, Title: "x"}).Return(errBoom).Once()

	// When each write runs, Then the failure is kept
	_, err := service.CreateTopic(ctx, 2026, TopicInput{Title: "x", StartMonth: 1, EndMonth: 1, Status: domain.StatusNotStarted})
	assert.ErrorIs(t, err, errBoom)
	assert.ErrorIs(t, service.UpdateTopic(ctx, "t1", TopicInput{Title: "x", StartMonth: 2, EndMonth: 4, Status: domain.StatusInProgress}), errBoom)
	_, err = service.AddMaterial(ctx, "t1", MaterialInput{Kind: domain.KindOther, Title: "x"})
	assert.ErrorIs(t, err, errBoom)
	assert.ErrorIs(t, service.UpdateMaterial(ctx, "m1", MaterialInput{Kind: domain.KindOther, Title: "x"}), errBoom)
}
