package study

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var learningHeadings = []string{"## Concepts learned", "## Key points and definitions", "## Difficulties and gaps"}

func fingerprintConcepts() []ConceptState {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return []ConceptState{
		{SessionID: "s1", Name: "lru", Status: StatusDemonstrated, UpdatedAt: at},
		{SessionID: "s1", Name: "fifo", Status: StatusIntroduced, UpdatedAt: at.Add(time.Minute)},
	}
}

func fingerprintEvidence() []Evidence {
	at := time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)
	return []Evidence{
		{SessionID: "s1", Concept: "lru", CreatedAt: at},
		{SessionID: "s1", Concept: "lru", CreatedAt: at.Add(time.Hour)},
	}
}

func TestLearningSummaryFingerprint_isStable_forTheSameInputInAnyOrder(t *testing.T) {
	// Given
	concepts := fingerprintConcepts()
	evidence := fingerprintEvidence()
	reversedConcepts := []ConceptState{concepts[1], concepts[0]}
	reversedEvidence := []Evidence{evidence[1], evidence[0]}

	// When
	first := LearningSummaryFingerprint("en", "m9", concepts, evidence)
	second := LearningSummaryFingerprint("en", "m9", reversedConcepts, reversedEvidence)

	// Then
	assert.Equal(t, first, second)
	assert.Len(t, first, 64)
}

func TestLearningSummaryFingerprint_changes_whenTheInputMoves(t *testing.T) {
	base := LearningSummaryFingerprint("en", "m9", fingerprintConcepts(), fingerprintEvidence())

	tests := []struct {
		name   string
		mutate func(language, lastID *string, concepts []ConceptState, evidence []Evidence) ([]ConceptState, []Evidence)
	}{
		{"language", func(language, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			*language = "pt"
			return c, e
		}},
		{"latest message", func(_, lastID *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			*lastID = "m10"
			return c, e
		}},
		{"concept status", func(_, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			c[1].Status = StatusPartiallyUnderstood
			return c, e
		}},
		{"concept update", func(_, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			c[0].UpdatedAt = c[0].UpdatedAt.Add(time.Second)
			return c, e
		}},
		{"concept name", func(_, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			c[1].Name = "fifo queue"
			return c, e
		}},
		{"newest proof", func(_, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			e[1].CreatedAt = e[1].CreatedAt.Add(time.Second)
			return c, e
		}},
		{"new proof of another concept", func(_, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			return c, append(e, Evidence{Concept: "fifo", CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)})
		}},
		{"concept added", func(_, _ *string, c []ConceptState, e []Evidence) ([]ConceptState, []Evidence) {
			return append(c, ConceptState{Name: "clock", Status: StatusIntroduced}), e
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			language, lastID := "en", "m9"
			concepts, evidence := tt.mutate(&language, &lastID, fingerprintConcepts(), fingerprintEvidence())

			// When
			got := LearningSummaryFingerprint(language, lastID, concepts, evidence)

			// Then
			assert.NotEqual(t, base, got)
		})
	}
}

func TestLearningSummaryFingerprint_ignoresAnOlderProof(t *testing.T) {
	// Given
	evidence := append(fingerprintEvidence(), Evidence{Concept: "lru", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})

	// When
	got := LearningSummaryFingerprint("en", "m9", fingerprintConcepts(), evidence)

	// Then
	assert.Equal(t, LearningSummaryFingerprint("en", "m9", fingerprintConcepts(), fingerprintEvidence()), got)
}

func TestValidateLearningSummary_acceptsTheThreeSectionsInOrder(t *testing.T) {
	// Given
	content := "## Concepts learned\n- **LRU**: evicts the least recently used entry.\n\n" +
		"## Key points and definitions  \n- O(1) with a map and a list.\n" +
		"## Difficulties and gaps\n- none\n"

	// When
	err := ValidateLearningSummary(content, learningHeadings)

	// Then
	assert.NoError(t, err)
}

func TestValidateLearningSummary_acceptsCodeBlocksInsideSections(t *testing.T) {
	// Given
	content := "## Concepts learned\n``inline``\n    ```\n```md\n## Concepts learned\n```js\n```\n" +
		"## Key points and definitions\n~~~~\n## Difficulties and gaps\n```\n~~~~\n" +
		"## Difficulties and gaps\n- c\n"

	// When
	err := ValidateLearningSummary(content, learningHeadings)

	// Then
	assert.NoError(t, err)
}

func TestValidateLearningSummary_acceptsContentAtTheCap(t *testing.T) {
	// Given
	prefix := "## Concepts learned\n- a\n## Key points and definitions\n- b\n## Difficulties and gaps\n- "
	content := prefix + strings.Repeat("é", MaxLearningSummaryRunes-len([]rune(prefix)))

	// When
	err := ValidateLearningSummary(content, learningHeadings)

	// Then
	assert.NoError(t, err)
}

func TestValidateLearningSummary_rejectsInvalidContent(t *testing.T) {
	valid := "## Concepts learned\n- a\n## Key points and definitions\n- b\n## Difficulties and gaps\n- c"
	tests := []struct {
		name    string
		content string
	}{
		{"blank", " \n\t "},
		{"over the cap", valid + strings.Repeat("x", MaxLearningSummaryRunes)},
		{"missing heading", "## Concepts learned\n- a\n## Difficulties and gaps\n- c"},
		{"missing last heading", "## Concepts learned\n- a\n## Key points and definitions\n- b"},
		{"out of order", "## Key points and definitions\n- b\n## Concepts learned\n- a\n## Difficulties and gaps\n- c"},
		{"duplicated", valid + "\n## Concepts learned\n- d"},
		{"empty first body", "## Concepts learned\n\n## Key points and definitions\n- b\n## Difficulties and gaps\n- c"},
		{"empty middle body", "## Concepts learned\n- a\n## Key points and definitions\n  \n## Difficulties and gaps\n- c"},
		{"empty last body", "## Concepts learned\n- a\n## Key points and definitions\n- b\n## Difficulties and gaps\n \n"},
		{"headings inside a backtick code block", "## Concepts learned\n- a\n```md\n## Key points and definitions\n- b\n## Difficulties and gaps\n- c\n```"},
		{"headings inside a tilde code block", "## Concepts learned\n- a\n~~~\n## Key points and definitions\n- b\n## Difficulties and gaps\n- c\n~~~"},
		{"headings after an unclosed code block", "## Concepts learned\n- a\n   ```\n## Key points and definitions\n- b\n## Difficulties and gaps\n- c"},
		{"code block closed by a shorter fence", "## Concepts learned\n- a\n````\n```\n## Key points and definitions\n- b\n## Difficulties and gaps\n- c\n````"},
		{"heading inside a line", "## Concepts learned\n- a\n- ## Key points and definitions\n- b\n## Difficulties and gaps\n- c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			err := ValidateLearningSummary(tt.content, learningHeadings)

			// Then
			assert.ErrorIs(t, err, ErrInvalidLearningSummary)
		})
	}
}

func messagesOfLength(lengths ...int) []Message {
	messages := make([]Message, len(lengths))
	for i, n := range lengths {
		messages[i] = Message{ID: string(rune('a' + i)), Content: strings.Repeat("x", n)}
	}
	return messages
}

func TestSplitForBudget_keepsEverything_whenItFits(t *testing.T) {
	// Given: each 30-rune message costs 10+8 = 18 tokens
	messages := messagesOfLength(30, 30, 30)

	// When
	overflow, kept := SplitForBudget(messages, 54)

	// Then
	assert.Empty(t, overflow)
	assert.Equal(t, messages, kept)
}

func TestSplitForBudget_movesTheOldestToTheOverflow_whenItDoesNotFit(t *testing.T) {
	// Given
	messages := messagesOfLength(30, 30, 30)

	// When
	overflow, kept := SplitForBudget(messages, 53)

	// Then
	assert.Equal(t, messages[:1], overflow)
	assert.Equal(t, messages[1:], kept)
}

func TestSplitForBudget_stopsAtTheFirstMessageThatDoesNotFit(t *testing.T) {
	// Given: the middle one is too big, the oldest would fit on its own
	messages := messagesOfLength(3, 300, 30)

	// When
	overflow, kept := SplitForBudget(messages, 40)

	// Then
	assert.Equal(t, messages[:2], overflow)
	assert.Equal(t, messages[2:], kept)
}

func TestSplitForBudget_alwaysKeepsTheNewest(t *testing.T) {
	// Given
	messages := messagesOfLength(30, 3000)

	// When
	overflow, kept := SplitForBudget(messages, 10)

	// Then
	assert.Equal(t, messages[:1], overflow)
	assert.Equal(t, messages[1:], kept)
}

func TestSplitForBudget_returnsNothing_forNoMessages(t *testing.T) {
	// When
	overflow, kept := SplitForBudget(nil, 10)

	// Then
	assert.Empty(t, overflow)
	assert.Empty(t, kept)
}

func TestErrNothingToSummarize_isDistinct(t *testing.T) {
	require.NotErrorIs(t, ErrNothingToSummarize, ErrInvalidLearningSummary)
	require.NotErrorIs(t, ErrLearningSummaryNotFound, ErrInvalidLearningSummary)
}
