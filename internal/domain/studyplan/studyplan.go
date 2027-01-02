// Package studyplan is the bounded context of the yearly study plan: a free
// planning aid, one plan per calendar year, holding topics with a month range,
// a user-set status, an ordered subtopic checklist and the materials used to
// study them. It is independent from folders, sessions and Progress. See
// specs/phases/phase-08-study-plan/01-plan-domain-and-persistence.md.
package studyplan

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

var (
	// ErrPlanExists is returned when the year already has a plan.
	ErrPlanExists = errors.New("the year already has a study plan")
	// ErrPlanNotFound is returned when the year has no plan.
	ErrPlanNotFound = errors.New("study plan not found")
	// ErrTopicNotFound is returned when no topic matches the given ID.
	ErrTopicNotFound = errors.New("study plan topic not found")
	// ErrSubtopicNotFound is returned when the topic has no subtopic with the given ID.
	ErrSubtopicNotFound = errors.New("study plan subtopic not found")
	// ErrMaterialNotFound is returned when no material matches the given ID.
	ErrMaterialNotFound = errors.New("study plan material not found")
	// ErrEmptyTitle is returned when a topic, subtopic or material has no title.
	ErrEmptyTitle = errors.New("title is required")
	// ErrInvalidMonthRange is returned when a topic's months are outside 1–12 or reversed.
	ErrInvalidMonthRange = errors.New("months must be between 1 and 12 and the start must not be after the end")
	// ErrInvalidStatus is returned for a status outside the four known values.
	ErrInvalidStatus = errors.New("invalid topic status")
	// ErrInvalidMaterialKind is returned for a material kind outside the known values.
	ErrInvalidMaterialKind = errors.New("invalid material kind")
	// ErrInvalidURL is returned when a material link is not an absolute http or https URL.
	ErrInvalidURL = errors.New("the link must be an http or https address")
	// ErrInvalidDirection is returned when a subtopic is moved neither up nor down.
	ErrInvalidDirection = errors.New("invalid move direction")
)

// Status is the user-set state of a topic; the checklist never changes it.
type Status string

// The four statuses a topic can have.
const (
	StatusNotStarted Status = "NOT_STARTED"
	StatusInProgress Status = "IN_PROGRESS"
	StatusDone       Status = "DONE"
	StatusDropped    Status = "DROPPED"
)

// MaterialKind is what a material is: a course, a book and so on.
type MaterialKind string

// The kinds of material.
const (
	KindCourse  MaterialKind = "COURSE"
	KindBook    MaterialKind = "BOOK"
	KindArticle MaterialKind = "ARTICLE"
	KindVideo   MaterialKind = "VIDEO"
	KindOther   MaterialKind = "OTHER"
)

// SubtopicStatus is where a subtopic stands; a topic has at most one
// subtopic IN_PROGRESS.
type SubtopicStatus string

// The three statuses a subtopic can have.
const (
	SubtopicPending    SubtopicStatus = "PENDING"
	SubtopicInProgress SubtopicStatus = "IN_PROGRESS"
	SubtopicDone       SubtopicStatus = "DONE"
)

// Direction is where a subtopic moves in the checklist.
type Direction string

// The two directions a subtopic can move.
const (
	DirectionUp   Direction = "UP"
	DirectionDown Direction = "DOWN"
)

// Plan is the study plan of one calendar year.
type Plan struct {
	ID        string
	Year      int
	Topics    []Topic
	CreatedAt time.Time
}

// Topic is something to study inside the plan's year, from StartMonth to
// EndMonth (1–12).
type Topic struct {
	ID         string
	PlanID     string
	Title      string
	StartMonth int
	EndMonth   int
	Status     Status
	Subtopics  []Subtopic // ordered by Position
	Materials  []Material
	CreatedAt  time.Time
}

// Subtopic is one checklist entry of a topic; Position is its place in the
// user's sequence, contiguous from 0, and does not depend on its status.
type Subtopic struct {
	ID       string
	TopicID  string
	Title    string
	Status   SubtopicStatus
	Position int
}

// Material is a source used to study a topic. URL is empty or an absolute
// http/https address.
type Material struct {
	ID        string
	TopicID   string
	Kind      MaterialKind
	Title     string
	URL       string
	CreatedAt time.Time
}

// ToggleResult is a topic after a subtopic was checked or unchecked, and
// whether to suggest marking the topic as done.
type ToggleResult struct {
	Topic             Topic
	SuggestCompletion bool
}

// ValidateTopic reports the first rule the topic breaks.
func ValidateTopic(t Topic) error {
	if strings.TrimSpace(t.Title) == "" {
		return ErrEmptyTitle
	}
	if t.StartMonth < 1 || t.EndMonth > 12 || t.StartMonth > t.EndMonth {
		return ErrInvalidMonthRange
	}
	switch t.Status {
	case StatusNotStarted, StatusInProgress, StatusDone, StatusDropped:
		return nil
	}
	return ErrInvalidStatus
}

// ValidateMaterial reports the first rule the material breaks.
func ValidateMaterial(m Material) error {
	if strings.TrimSpace(m.Title) == "" {
		return ErrEmptyTitle
	}
	switch m.Kind {
	case KindCourse, KindBook, KindArticle, KindVideo, KindOther:
	default:
		return ErrInvalidMaterialKind
	}
	if m.URL == "" {
		return nil
	}
	parsed, err := url.Parse(m.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return ErrInvalidURL
	}
	return nil
}

// IsOverdue reports whether the topic's end month of the plan's year has
// finished (today is on or after the first day of the next month, local time)
// while the topic is neither done nor dropped.
func IsOverdue(t Topic, year int, today time.Time) bool {
	if t.Status == StatusDone || t.Status == StatusDropped {
		return false
	}
	endsAt := time.Date(year, time.Month(t.EndMonth)+1, 1, 0, 0, 0, 0, today.Location())
	return !today.Before(endsAt)
}

// Progress returns how many of the topic's subtopics are done, and how many there are.
func Progress(t Topic) (done, total int) {
	for _, s := range t.Subtopics {
		if s.Status == SubtopicDone {
			done++
		}
	}
	return done, len(t.Subtopics)
}

// ToggleSubtopic checks or unchecks a subtopic: a pending or in-progress one
// becomes done, a done one becomes pending. Completion is suggested only when
// this check made every subtopic done and the topic is not started or in
// progress.
func ToggleSubtopic(t Topic, subtopicID string) (ToggleResult, error) {
	index := indexOf(t.Subtopics, subtopicID)
	if index < 0 {
		return ToggleResult{}, ErrSubtopicNotFound
	}
	out := withSubtopics(t, t.Subtopics)
	checked := out.Subtopics[index].Status != SubtopicDone
	out.Subtopics[index].Status = SubtopicPending
	if checked {
		out.Subtopics[index].Status = SubtopicDone
	}
	done, total := Progress(out)
	open := out.Status == StatusNotStarted || out.Status == StatusInProgress
	return ToggleResult{Topic: out, SuggestCompletion: checked && done == total && open}, nil
}

// StartSubtopic marks a subtopic as the one in progress, reopening it if it
// was done, and turns the topic's previous in-progress subtopic back to
// pending. The topic's own status is not changed.
func StartSubtopic(t Topic, subtopicID string) (Topic, error) {
	index := indexOf(t.Subtopics, subtopicID)
	if index < 0 {
		return Topic{}, ErrSubtopicNotFound
	}
	out := withSubtopics(t, t.Subtopics)
	for i := range out.Subtopics {
		if out.Subtopics[i].Status == SubtopicInProgress {
			out.Subtopics[i].Status = SubtopicPending
		}
	}
	out.Subtopics[index].Status = SubtopicInProgress
	return out, nil
}

// StopSubtopic turns the in-progress subtopic back to pending, leaving the
// topic with none in progress; any other subtopic is unchanged.
func StopSubtopic(t Topic, subtopicID string) (Topic, error) {
	index := indexOf(t.Subtopics, subtopicID)
	if index < 0 {
		return Topic{}, ErrSubtopicNotFound
	}
	out := withSubtopics(t, t.Subtopics)
	if out.Subtopics[index].Status == SubtopicInProgress {
		out.Subtopics[index].Status = SubtopicPending
	}
	return out, nil
}

// CurrentSubtopic returns the topic's in-progress subtopic, if it has one.
func CurrentSubtopic(t Topic) (Subtopic, bool) {
	for _, s := range t.Subtopics {
		if s.Status == SubtopicInProgress {
			return s, true
		}
	}
	return Subtopic{}, false
}

// AddSubtopic appends a pending subtopic at the end of the checklist.
func AddSubtopic(t Topic, id, title string) (Topic, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Topic{}, ErrEmptyTitle
	}
	subs := append(append([]Subtopic(nil), t.Subtopics...), Subtopic{ID: id, TopicID: t.ID, Title: title, Status: SubtopicPending})
	return withSubtopics(t, subs), nil
}

// RenameSubtopic replaces a subtopic's title.
func RenameSubtopic(t Topic, subtopicID, title string) (Topic, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Topic{}, ErrEmptyTitle
	}
	index := indexOf(t.Subtopics, subtopicID)
	if index < 0 {
		return Topic{}, ErrSubtopicNotFound
	}
	out := withSubtopics(t, t.Subtopics)
	out.Subtopics[index].Title = title
	return out, nil
}

// RemoveSubtopic deletes a subtopic and keeps the positions contiguous.
func RemoveSubtopic(t Topic, subtopicID string) (Topic, error) {
	index := indexOf(t.Subtopics, subtopicID)
	if index < 0 {
		return Topic{}, ErrSubtopicNotFound
	}
	subs := append(append([]Subtopic(nil), t.Subtopics[:index]...), t.Subtopics[index+1:]...)
	return withSubtopics(t, subs), nil
}

// MoveSubtopic swaps a subtopic with the one above or below it; at the edges
// nothing changes.
func MoveSubtopic(t Topic, subtopicID string, direction Direction) (Topic, error) {
	index := indexOf(t.Subtopics, subtopicID)
	if index < 0 {
		return Topic{}, ErrSubtopicNotFound
	}
	var target int
	switch direction {
	case DirectionUp:
		target = index - 1
	case DirectionDown:
		target = index + 1
	default:
		return Topic{}, ErrInvalidDirection
	}
	out := withSubtopics(t, t.Subtopics)
	if target < 0 || target >= len(out.Subtopics) {
		return out, nil
	}
	out.Subtopics[index], out.Subtopics[target] = out.Subtopics[target], out.Subtopics[index]
	return withSubtopics(out, out.Subtopics), nil
}

// SortTopics orders topics by start month, then end month, then creation time.
func SortTopics(topics []Topic) {
	slices.SortStableFunc(topics, func(a, b Topic) int {
		if c := cmp.Compare(a.StartMonth, b.StartMonth); c != 0 {
			return c
		}
		if c := cmp.Compare(a.EndMonth, b.EndMonth); c != 0 {
			return c
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
}

func indexOf(subs []Subtopic, id string) int {
	for i, s := range subs {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// withSubtopics returns a copy of the topic holding a copy of subs, with
// positions renumbered from 0 in slice order.
func withSubtopics(t Topic, subs []Subtopic) Topic {
	out := t
	out.Subtopics = make([]Subtopic, len(subs))
	for i, s := range subs {
		s.Position = i
		out.Subtopics[i] = s
	}
	return out
}
