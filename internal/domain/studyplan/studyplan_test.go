package studyplan

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validTopic() Topic {
	return Topic{ID: "t1", PlanID: "p1", Title: "Kubernetes", StartMonth: 2, EndMonth: 4, Status: StatusInProgress}
}

func TestValidateTopic_acceptsAValidTopic(t *testing.T) {
	// Given a topic with a title, a Feb–Apr range and a known status
	topic := validTopic()

	// When it is validated
	err := ValidateTopic(topic)

	// Then it passes
	assert.NoError(t, err)
}

func TestValidateTopic_acceptsASingleMonthAndTheYearEdges(t *testing.T) {
	// Given topics in January only, December only and the whole year
	for _, months := range [][2]int{{1, 1}, {12, 12}, {1, 12}} {
		topic := validTopic()
		topic.StartMonth, topic.EndMonth = months[0], months[1]

		// When each is validated
		err := ValidateTopic(topic)

		// Then it passes
		assert.NoError(t, err, "months %v", months)
	}
}

func TestValidateTopic_rejectsABlankTitle(t *testing.T) {
	// Given a topic whose title is only spaces
	topic := validTopic()
	topic.Title = "   "

	// When it is validated
	err := ValidateTopic(topic)

	// Then the title is required
	assert.ErrorIs(t, err, ErrEmptyTitle)
}

func TestValidateTopic_rejectsMonthsOutsideTheYearOrReversed(t *testing.T) {
	// Given ranges that start before January, end after December or end before they start
	for _, months := range [][2]int{{0, 3}, {1, 13}, {5, 4}, {13, 13}, {0, 0}} {
		topic := validTopic()
		topic.StartMonth, topic.EndMonth = months[0], months[1]

		// When each is validated
		err := ValidateTopic(topic)

		// Then the range is refused
		assert.ErrorIs(t, err, ErrInvalidMonthRange, "months %v", months)
	}
}

func TestValidateTopic_rejectsAnUnknownStatus(t *testing.T) {
	// Given a topic with a status outside the four values
	topic := validTopic()
	topic.Status = "PAUSED"

	// When it is validated
	err := ValidateTopic(topic)

	// Then the status is refused
	assert.ErrorIs(t, err, ErrInvalidStatus)
}

func TestValidateTopic_acceptsEveryKnownStatus(t *testing.T) {
	// Given each of the four statuses
	for _, status := range []Status{StatusNotStarted, StatusInProgress, StatusDone, StatusDropped} {
		topic := validTopic()
		topic.Status = status

		// When validated, Then it passes
		assert.NoError(t, ValidateTopic(topic), status)
	}
}

func TestValidateMaterial_acceptsAnEmptyOrHTTPURL(t *testing.T) {
	// Given materials with no link, an https link and an http link
	for _, url := range []string{"", "https://example.com/x", "http://example.com"} {
		material := Material{Kind: KindBook, Title: "DDIA", URL: url}

		// When validated, Then it passes
		assert.NoError(t, ValidateMaterial(material), url)
	}
}

func TestValidateMaterial_rejectsUnsafeOrRelativeURLs(t *testing.T) {
	// Given links with other schemes, no scheme or no host
	for _, url := range []string{"javascript:alert(1)", "file:///etc/passwd", "example.com", "ftp://x", "https://", "http:///path", "/relative", "https://:443", "http://:80/path"} {
		material := Material{Kind: KindArticle, Title: "Doc", URL: url}

		// When validated
		err := ValidateMaterial(material)

		// Then the link is refused
		assert.ErrorIs(t, err, ErrInvalidURL, url)
	}
}

func TestValidateMaterial_rejectsABlankTitle(t *testing.T) {
	// Given a material without a title
	material := Material{Kind: KindCourse, Title: " "}

	// When validated, Then the title is required
	assert.ErrorIs(t, ValidateMaterial(material), ErrEmptyTitle)
}

func TestValidateMaterial_checksTheKind(t *testing.T) {
	// Given every known kind and an unknown one
	for _, kind := range []MaterialKind{KindCourse, KindBook, KindArticle, KindVideo, KindOther} {
		assert.NoError(t, ValidateMaterial(Material{Kind: kind, Title: "x"}), kind)
	}
	// When an unknown kind is validated, Then it is refused
	assert.ErrorIs(t, ValidateMaterial(Material{Kind: "PODCAST", Title: "x"}), ErrInvalidMaterialKind)
}

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 10, 0, 0, 0, time.Local)
}

func TestIsOverdue_onlyAfterTheEndMonthHasFinished(t *testing.T) {
	// Given a Feb–Apr 2026 topic in progress
	topic := validTopic()

	// When checked on the last day of April and on the first of May
	// Then it becomes overdue only in May
	assert.False(t, IsOverdue(topic, 2026, date(2026, time.April, 30)))
	assert.True(t, IsOverdue(topic, 2026, date(2026, time.May, 1)))
	assert.True(t, IsOverdue(topic, 2026, date(2027, time.January, 15)))
	assert.False(t, IsOverdue(topic, 2027, date(2026, time.December, 1)))
}

func TestIsOverdue_startsAtMidnightOfTheNextMonth(t *testing.T) {
	// Given a topic ending in April 2026
	topic := validTopic()

	// When checked one nanosecond before and exactly at May 1st 00:00
	edge := time.Date(2026, time.May, 1, 0, 0, 0, 0, time.Local)

	// Then the switch happens exactly at midnight
	assert.False(t, IsOverdue(topic, 2026, edge.Add(-time.Nanosecond)))
	assert.True(t, IsOverdue(topic, 2026, edge))
}

func TestIsOverdue_decemberEndsWithTheYear(t *testing.T) {
	// Given a topic ending in December 2026
	topic := validTopic()
	topic.EndMonth = 12

	// Then it is not overdue on December 31st and is on January 1st
	assert.False(t, IsOverdue(topic, 2026, date(2026, time.December, 31)))
	assert.True(t, IsOverdue(topic, 2026, date(2027, time.January, 1)))
}

func TestIsOverdue_neverForDoneOrDroppedTopics(t *testing.T) {
	// Given a past topic that is done, dropped or not started
	for status, want := range map[Status]bool{StatusDone: false, StatusDropped: false, StatusNotStarted: true} {
		topic := validTopic()
		topic.Status = status

		// When checked after its end, Then only the unfinished one is overdue
		assert.Equal(t, want, IsOverdue(topic, 2026, date(2026, time.June, 1)), status)
	}
}

func subtopics(done ...bool) []Subtopic {
	subs := make([]Subtopic, len(done))
	for i, d := range done {
		subs[i] = Subtopic{ID: string(rune('a' + i)), TopicID: "t1", Title: string(rune('A' + i)), Done: d, Position: i}
	}
	return subs
}

func TestProgress_countsDoneSubtopics(t *testing.T) {
	// Given a topic with 5 subtopics, 3 done
	topic := validTopic()
	topic.Subtopics = subtopics(true, false, true, true, false)

	// When its progress is read
	done, total := Progress(topic)

	// Then it is 3/5
	assert.Equal(t, 3, done)
	assert.Equal(t, 5, total)
}

func TestToggleSubtopic_suggestsCompletionWhenTheLastPendingIsChecked(t *testing.T) {
	// Given an in-progress and a not-started topic with one pending subtopic
	for _, status := range []Status{StatusInProgress, StatusNotStarted} {
		topic := validTopic()
		topic.Status = status
		topic.Subtopics = subtopics(true, false)

		// When the pending one is checked
		result, err := ToggleSubtopic(topic, "b")

		// Then every subtopic is done, completion is suggested and the status is unchanged
		require.NoError(t, err)
		assert.True(t, result.SuggestCompletion, status)
		assert.True(t, result.Topic.Subtopics[1].Done)
		assert.Equal(t, status, result.Topic.Status)
	}
}

func TestToggleSubtopic_doesNotSuggestWhenOthersArePending(t *testing.T) {
	// Given a topic with two pending subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(false, false)

	// When one is checked
	result, err := ToggleSubtopic(topic, "a")

	// Then it is done, the other is not, and nothing is suggested
	require.NoError(t, err)
	assert.True(t, result.Topic.Subtopics[0].Done)
	assert.False(t, result.Topic.Subtopics[1].Done)
	assert.False(t, result.SuggestCompletion)
}

func TestToggleSubtopic_neverSuggestsForDoneOrDroppedTopics(t *testing.T) {
	// Given done and dropped topics with one pending subtopic
	for _, status := range []Status{StatusDone, StatusDropped} {
		topic := validTopic()
		topic.Status = status
		topic.Subtopics = subtopics(true, false)

		// When it is checked
		result, err := ToggleSubtopic(topic, "b")

		// Then nothing is suggested
		require.NoError(t, err)
		assert.False(t, result.SuggestCompletion, status)
	}
}

func TestToggleSubtopic_uncheckingNeverSuggests(t *testing.T) {
	// Given a topic whose subtopics are all done
	topic := validTopic()
	topic.Subtopics = subtopics(true, true)

	// When one is unchecked
	result, err := ToggleSubtopic(topic, "a")

	// Then it is pending again and nothing is suggested
	require.NoError(t, err)
	assert.False(t, result.Topic.Subtopics[0].Done)
	assert.False(t, result.SuggestCompletion)
}

func TestToggleSubtopic_doesNotChangeTheCallersTopic(t *testing.T) {
	// Given a topic with a pending subtopic
	topic := validTopic()
	topic.Subtopics = subtopics(false)

	// When it is toggled
	_, err := ToggleSubtopic(topic, "a")

	// Then the original value is untouched
	require.NoError(t, err)
	assert.False(t, topic.Subtopics[0].Done)
}

func TestToggleSubtopic_reportsAnUnknownSubtopic(t *testing.T) {
	// Given a topic without that subtopic
	topic := validTopic()
	topic.Subtopics = subtopics(false)

	// When it is toggled, Then it is not found
	_, err := ToggleSubtopic(topic, "zzz")
	assert.ErrorIs(t, err, ErrSubtopicNotFound)
}

func titles(subs []Subtopic) []string {
	out := make([]string, len(subs))
	for i, s := range subs {
		out[i] = s.Title
		if s.Position != i {
			out[i] += "!badpos"
		}
	}
	return out
}

func TestAddSubtopic_appendsAtTheEnd(t *testing.T) {
	// Given a topic with two subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(true, false)

	// When a third is added with surrounding spaces
	got, err := AddSubtopic(topic, "c", "  Helm ")

	// Then it is last, pending, trimmed and owned by the topic
	require.NoError(t, err)
	assert.Equal(t, []string{"A", "B", "Helm"}, titles(got.Subtopics))
	assert.Equal(t, Subtopic{ID: "c", TopicID: "t1", Title: "Helm", Done: false, Position: 2}, got.Subtopics[2])
	assert.Len(t, topic.Subtopics, 2)
}

func TestAddSubtopic_rejectsABlankTitle(t *testing.T) {
	// Given a topic
	topic := validTopic()

	// When a blank subtopic is added, Then it is refused
	_, err := AddSubtopic(topic, "c", " ")
	assert.ErrorIs(t, err, ErrEmptyTitle)
}

func TestRenameSubtopic(t *testing.T) {
	// Given a topic with two subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(false, false)

	// When the first is renamed
	got, err := RenameSubtopic(topic, "a", " Cache — DDIA ch. 5 ")

	// Then only its trimmed title changes
	require.NoError(t, err)
	assert.Equal(t, []string{"Cache — DDIA ch. 5", "B"}, titles(got.Subtopics))
	assert.Equal(t, "A", topic.Subtopics[0].Title)

	// And a blank title or an unknown id are refused
	_, err = RenameSubtopic(topic, "b", "")
	assert.ErrorIs(t, err, ErrEmptyTitle)
	_, err = RenameSubtopic(topic, "zzz", "x")
	assert.ErrorIs(t, err, ErrSubtopicNotFound)
}

func TestRemoveSubtopic_repacksPositions(t *testing.T) {
	// Given a topic with three subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(false, false, false)

	// When the second is removed
	got, err := RemoveSubtopic(topic, "b")

	// Then positions 0 and 1 remain, in order
	require.NoError(t, err)
	assert.Equal(t, []string{"A", "C"}, titles(got.Subtopics))
	assert.Len(t, topic.Subtopics, 3)

	// And removing the first leaves the others from position 0
	first, err := RemoveSubtopic(topic, "a")
	require.NoError(t, err)
	assert.Equal(t, []string{"B", "C"}, titles(first.Subtopics))

	// And an unknown id is refused
	_, err = RemoveSubtopic(topic, "zzz")
	assert.ErrorIs(t, err, ErrSubtopicNotFound)
}

func TestMoveSubtopic_swapsWithTheNeighbour(t *testing.T) {
	// Given a topic with three subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(false, false, false)

	// When the second moves up and, separately, down
	up, err := MoveSubtopic(topic, "b", DirectionUp)
	require.NoError(t, err)
	down, err := MoveSubtopic(topic, "b", DirectionDown)
	require.NoError(t, err)

	// Then it swaps with the one above or below, positions stay contiguous
	assert.Equal(t, []string{"B", "A", "C"}, titles(up.Subtopics))
	assert.Equal(t, []string{"A", "C", "B"}, titles(down.Subtopics))
	assert.Equal(t, []string{"A", "B", "C"}, titles(topic.Subtopics))
}

func TestMoveSubtopic_isANoOpAtTheEdges(t *testing.T) {
	// Given a topic with three subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(false, false, false)

	// When the first moves up and the last moves down
	first, err := MoveSubtopic(topic, "a", DirectionUp)
	require.NoError(t, err)
	last, err := MoveSubtopic(topic, "c", DirectionDown)
	require.NoError(t, err)

	// Then nothing changes
	assert.Equal(t, []string{"A", "B", "C"}, titles(first.Subtopics))
	assert.Equal(t, []string{"A", "B", "C"}, titles(last.Subtopics))
}

func TestMoveSubtopic_rejectsAnUnknownSubtopicOrDirection(t *testing.T) {
	// Given a topic with two subtopics
	topic := validTopic()
	topic.Subtopics = subtopics(false, false)

	// When an unknown subtopic or direction is used, Then each is refused
	_, err := MoveSubtopic(topic, "zzz", DirectionUp)
	assert.ErrorIs(t, err, ErrSubtopicNotFound)
	_, err = MoveSubtopic(topic, "a", "SIDEWAYS")
	assert.ErrorIs(t, err, ErrInvalidDirection)
}

func TestSortTopics_byStartThenEndThenCreation(t *testing.T) {
	// Given topics out of order
	base := date(2026, time.January, 1)
	topics := []Topic{
		{ID: "late", StartMonth: 6, EndMonth: 7, CreatedAt: base},
		{ID: "long", StartMonth: 2, EndMonth: 9, CreatedAt: base},
		{ID: "short-new", StartMonth: 2, EndMonth: 4, CreatedAt: base.Add(time.Hour)},
		{ID: "short-old", StartMonth: 2, EndMonth: 4, CreatedAt: base},
	}

	// When sorted
	SortTopics(topics)

	// Then the order is by start, end and creation
	ids := []string{topics[0].ID, topics[1].ID, topics[2].ID, topics[3].ID}
	assert.Equal(t, []string{"short-old", "short-new", "long", "late"}, ids)
}
