package study

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxLearningSummaryRunes caps the content of a learning summary.
const MaxLearningSummaryRunes = 16_000

var (
	// ErrLearningSummaryNotFound is returned when a session has no learning
	// summary yet.
	ErrLearningSummaryNotFound = errors.New("learning summary not found")
	// ErrInvalidLearningSummary is returned when generated content does not
	// have the expected format.
	ErrInvalidLearningSummary = errors.New("invalid learning summary")
	// ErrNothingToSummarize is returned when a session has neither a
	// conversation summary nor a user message to learn from.
	ErrNothingToSummarize = errors.New("nothing to summarize")
)

// LearningSummary is the stored, LLM-written account of what the user learned
// in a session: one per session, replaced when generated again. It is
// untrusted LLM output. Fingerprint is the one of the input it was written
// from (see LearningSummaryFingerprint). See
// specs/phases/phase-04-tutor/06-learning-summary-domain-and-persistence.md.
type LearningSummary struct {
	SessionID   string
	Content     string
	Model       string
	Language    string
	Fingerprint string
	CreatedAt   time.Time
}

// LearningSummaryView is the stored learning summary (nil when there is none)
// and whether the session moved on since it was written.
type LearningSummaryView struct {
	Current *LearningSummary
	Stale   bool
}

// LearningSummaryRepository persists the single learning summary of each
// session.
type LearningSummaryRepository interface {
	// Get returns the session's learning summary, or ErrLearningSummaryNotFound.
	Get(ctx context.Context, sessionID string) (LearningSummary, error)
	// Save inserts or replaces the session's learning summary.
	Save(ctx context.Context, summary LearningSummary) error
}

// LearningSummaryFingerprint is a hash of the assistant language, the id of
// the session's latest message and, per concept, its name, status, update
// time and the time of its newest proof. Two equal fingerprints mean a
// learning summary written for one is still current for the other. The order
// of concepts and evidence does not matter.
func LearningSummaryFingerprint(language, lastMessageID string, concepts []ConceptState, evidence []Evidence) string {
	newestProof := make(map[string]time.Time, len(concepts))
	for _, proof := range evidence {
		if proof.CreatedAt.After(newestProof[proof.Concept]) {
			newestProof[proof.Concept] = proof.CreatedAt
		}
	}
	var lines []string
	for _, concept := range concepts {
		lines = append(lines, fmt.Sprintf("concept %q %q %d", concept.Name, concept.Status, concept.UpdatedAt.UnixNano()))
	}
	for name, at := range newestProof {
		lines = append(lines, fmt.Sprintf("proof %q %d", name, at.UnixNano()))
	}
	sort.Strings(lines)

	var b strings.Builder
	fmt.Fprintf(&b, "language %q\nlast %q\n", language, lastMessageID)
	b.WriteString(strings.Join(lines, "\n"))
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// ValidateLearningSummary checks that content is not blank, has at most
// MaxLearningSummaryRunes runes and has each of headings as a line of its own,
// exactly once and in order, each followed by a non-blank line before the
// next heading. Lines inside fenced code blocks are section body, never
// headings. It returns an error wrapping ErrInvalidLearningSummary.
func ValidateLearningSummary(content string, headings []string) error {
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("%w: blank content", ErrInvalidLearningSummary)
	}
	if utf8.RuneCountInString(content) > MaxLearningSummaryRunes {
		return fmt.Errorf("%w: over %d runes", ErrInvalidLearningSummary, MaxLearningSummaryRunes)
	}
	next := 0
	hasBody := true
	fence := ""
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimRight(line, " \t\r")
		index := -1
		if fence == "" {
			index = indexOf(headings, line)
		}
		fence = nextFence(fence, line)
		if index < 0 {
			hasBody = hasBody || strings.TrimSpace(line) != ""
			continue
		}
		if index != next {
			return fmt.Errorf("%w: %q is duplicated or out of order", ErrInvalidLearningSummary, line)
		}
		if !hasBody {
			return fmt.Errorf("%w: %q has an empty body", ErrInvalidLearningSummary, headings[next-1])
		}
		next++
		hasBody = false
	}
	if next != len(headings) {
		return fmt.Errorf("%w: missing %q", ErrInvalidLearningSummary, headings[next])
	}
	if !hasBody {
		return fmt.Errorf("%w: %q has an empty body", ErrInvalidLearningSummary, headings[next-1])
	}
	return nil
}

// fenceOf returns the opening run of a Markdown code fence line (three or
// more backticks or tildes, indented by at most three spaces), or "".
func fenceOf(line string) string {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" {
		return ""
	}
	marker := trimmed[0]
	if marker != '`' && marker != '~' {
		return ""
	}
	run := len(trimmed) - len(strings.TrimLeft(trimmed, string(marker)))
	if run < 3 {
		return ""
	}
	return trimmed[:run]
}

// nextFence returns the fence still open after line, given the one open
// before it: a line opens a fence when none is open, and closes the open one
// with the same marker at least as long and nothing after it.
func nextFence(open, line string) string {
	run := fenceOf(line)
	if open == "" {
		return run
	}
	if run != "" && run[0] == open[0] && len(run) >= len(open) && strings.TrimSpace(line) == run {
		return ""
	}
	return open
}

func indexOf(values []string, value string) int {
	for i, candidate := range values {
		if candidate == value {
			return i
		}
	}
	return -1
}

// SplitForBudget keeps the newest messages whose summed EstimateTokens of
// their content fits budget and returns the older ones as overflow, both in
// conversation order. It stops at the first message (from the newest) that
// does not fit. The newest message is always kept, even when it alone exceeds
// the budget.
func SplitForBudget(messages []Message, budget int) (overflow, kept []Message) {
	if len(messages) == 0 {
		return nil, nil
	}
	start := len(messages) - 1
	used := EstimateTokens(messages[start].Content)
	for start > 0 {
		cost := EstimateTokens(messages[start-1].Content)
		if used+cost > budget {
			break
		}
		used += cost
		start--
	}
	return messages[:start], messages[start:]
}
