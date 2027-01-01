package study

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	applicationstudymocks "github.com/santaniello/athena/internal/application/study/mocks"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	knowledgemocks "github.com/santaniello/athena/internal/domain/knowledge/mocks"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	llmmocks "github.com/santaniello/athena/internal/domain/llm/mocks"
	domainprofile "github.com/santaniello/athena/internal/domain/profile"
	profilemocks "github.com/santaniello/athena/internal/domain/profile/mocks"
	domainstudy "github.com/santaniello/athena/internal/domain/study"
	studymocks "github.com/santaniello/athena/internal/domain/study/mocks"
)

const validLearningSummaryPT = "## Conceitos aprendidos\n- **LRU**: remove o menos usado.\n" +
	"## Pontos-chave e definições\n- O(1) com mapa e lista.\n" +
	"## Dificuldades e lacunas\n- nenhum"

var learningNow = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

type learningSummaryFixture struct {
	sessions      *studymocks.MockSessionRepository
	messages      *studymocks.MockMessageRepository
	conversations *studymocks.MockConversationSummaryRepository
	concepts      *studymocks.MockConceptStateRepository
	evidence      *studymocks.MockEvidenceRepository
	repo          *studymocks.MockLearningSummaryRepository
	notes         *knowledgemocks.MockRetriever
	profiles      *profilemocks.MockStore
	llm           *llmmocks.MockProvider
	summarizer    *applicationstudymocks.MockConversationSummarizer
	window        *applicationstudymocks.MockSummaryWindowSource
	service       *LearningSummaryService
}

func newLearningSummaryFixture(t *testing.T) *learningSummaryFixture {
	t.Helper()
	f := &learningSummaryFixture{
		sessions:      studymocks.NewMockSessionRepository(t),
		messages:      studymocks.NewMockMessageRepository(t),
		conversations: studymocks.NewMockConversationSummaryRepository(t),
		concepts:      studymocks.NewMockConceptStateRepository(t),
		evidence:      studymocks.NewMockEvidenceRepository(t),
		repo:          studymocks.NewMockLearningSummaryRepository(t),
		notes:         knowledgemocks.NewMockRetriever(t),
		profiles:      profilemocks.NewMockStore(t),
		llm:           llmmocks.NewMockProvider(t),
		summarizer:    applicationstudymocks.NewMockConversationSummarizer(t),
		window:        applicationstudymocks.NewMockSummaryWindowSource(t),
	}
	f.service = NewLearningSummaryService(LearningSummaryDeps{
		Sessions: f.sessions, Messages: f.messages, ConversationSummaries: f.conversations,
		Concepts: f.concepts, Evidence: f.evidence, LearningSummaries: f.repo, Notes: f.notes,
		Profiles: f.profiles, LLM: f.llm, Summarizer: f.summarizer, Window: f.window,
	})
	f.service.now = func() time.Time { return learningNow }
	return f
}

var (
	learningSession  = domainstudy.Session{ID: "s1", Topic: "Cache eviction", Goal: "Interviews"}
	learningConcepts = []domainstudy.ConceptState{{SessionID: "s1", Name: "lru", Status: domainstudy.StatusDemonstrated, UpdatedAt: learningNow}}
	learningEvidence = []domainstudy.Evidence{{SessionID: "s1", Concept: "lru", Assessment: domainstudy.AssessmentCorrect, Description: "explained LRU", CreatedAt: learningNow}}
	learningMessages = []domainstudy.Message{
		{ID: "m4", SessionID: "s1", Role: domainstudy.RoleUser, Content: "Is LRU O(1)?"},
		{ID: "m5", SessionID: "s1", Role: domainstudy.RoleAssistant, Content: "Yes, with a map and a list."},
	}
	earlierSummary = domainstudy.ConversationSummary{SessionID: "s1", Content: "## Progress\n- FIFO", CoversUntilMessageID: "m3"}
)

// expectInputs sets up the reads of a generation with an earlier summary.
func (f *learningSummaryFixture) expectInputs(ctx context.Context) {
	f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: "pt"}, nil).Once()
	f.conversations.EXPECT().Get(ctx, "s1").Return(earlierSummary, nil).Once()
	f.messages.EXPECT().ListAfter(ctx, "s1", "m3").Return(learningMessages, nil).Once()
	f.concepts.EXPECT().ListBySession(ctx, "s1").Return(learningConcepts, nil).Once()
	f.evidence.EXPECT().ListBySession(ctx, "s1").Return(learningEvidence, nil).Once()
}

func learningRequest(check func(user string) bool) interface{} {
	return mock.MatchedBy(func(req domainllm.ChatRequest) bool {
		return req.SessionID == "s1" && req.Task == domainllm.TaskLearningSummary && len(req.Messages) == 2 &&
			check(req.Messages[1].Content)
	})
}

func TestGenerateLearningSummary_savesTheValidatedSummaryWithTheFingerprintOfItsInput(t *testing.T) {
	// Given a session with an earlier summary, recent messages, concepts and notes
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.expectInputs(ctx)
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{
		Chunks: []domainknowledge.ScoredChunk{{Chunk: domainknowledge.Chunk{FilePath: "cache.md", Content: "LRU note"}}},
	}, nil).Once()
	f.llm.EXPECT().Chat(ctx, learningRequest(func(user string) bool {
		return strings.Contains(user, "## Progress\n- FIFO") && strings.Contains(user, "Is LRU O(1)?") &&
			strings.Contains(user, "explained LRU") && strings.Contains(user, "LRU note")
	})).Return(domainllm.ChatResponse{Content: "```markdown\n" + validLearningSummaryPT + "\n```", Model: "anthropic/x"}, nil).Once()
	want := domainstudy.LearningSummary{
		SessionID: "s1", Content: validLearningSummaryPT, Model: "anthropic/x", Language: "pt",
		Fingerprint: domainstudy.LearningSummaryFingerprint("pt", "m5", learningConcepts, learningEvidence),
		CreatedAt:   learningNow,
	}
	f.repo.EXPECT().Save(ctx, want).Return(nil).Once()

	// When
	got, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestGenerateLearningSummary_readsEveryMessage_whenThereIsNoEarlierSummary(t *testing.T) {
	// Given a session that was never compacted
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: "en"}, nil).Once()
	f.conversations.EXPECT().Get(ctx, "s1").Return(domainstudy.ConversationSummary{}, domainstudy.ErrConversationSummaryNotFound).Once()
	f.messages.EXPECT().ListAfter(ctx, "s1", "").Return(learningMessages, nil).Once()
	f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.evidence.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, nil).Once()
	content := "## Concepts learned\n- LRU\n## Key points and definitions\n- O(1)\n## Difficulties and gaps\n- none"
	f.llm.EXPECT().Chat(ctx, learningRequest(func(user string) bool {
		return strings.Contains(user, "<earlier_conversation_summary>\n(none)\n")
	})).Return(domainllm.ChatResponse{Content: content, Model: "m"}, nil).Once()
	f.repo.EXPECT().Save(ctx, mock.MatchedBy(func(s domainstudy.LearningSummary) bool {
		return s.Language == "en" && s.Fingerprint == domainstudy.LearningSummaryFingerprint("en", "m5", nil, nil)
	})).Return(nil).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.NoError(t, err)
}

func TestGenerateLearningSummary_usesTheEarlierSummaryCursor_whenNoMessageCameAfterIt(t *testing.T) {
	// Given a compacted session with nothing after the cursor
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: "pt"}, nil).Once()
	f.conversations.EXPECT().Get(ctx, "s1").Return(earlierSummary, nil).Once()
	f.messages.EXPECT().ListAfter(ctx, "s1", "m3").Return(nil, nil).Once()
	f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.evidence.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, nil).Once()
	f.llm.EXPECT().Chat(ctx, learningRequest(func(string) bool { return true })).
		Return(domainllm.ChatResponse{Content: validLearningSummaryPT, Model: "m"}, nil).Once()
	f.repo.EXPECT().Save(ctx, mock.MatchedBy(func(s domainstudy.LearningSummary) bool {
		return s.Fingerprint == domainstudy.LearningSummaryFingerprint("pt", "m3", nil, nil)
	})).Return(nil).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.NoError(t, err)
}

func TestGenerateLearningSummary_foldsTheOverflowInMemory(t *testing.T) {
	// Given a small model window and an old message too large for its budget
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	old := domainstudy.Message{ID: "m1", SessionID: "s1", Role: domainstudy.RoleUser, Content: strings.Repeat("x", 9000)}
	recent := domainstudy.Message{ID: "m2", SessionID: "s1", Role: domainstudy.RoleUser, Content: "recent question"}
	f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: "pt"}, nil).Once()
	f.conversations.EXPECT().Get(ctx, "s1").Return(domainstudy.ConversationSummary{}, domainstudy.ErrConversationSummaryNotFound).Once()
	f.messages.EXPECT().ListAfter(ctx, "s1", "").Return([]domainstudy.Message{old, recent}, nil).Once()
	f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.evidence.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.window.EXPECT().Tokens().Return(8_000).Once() // budget 2,000 tokens
	f.summarizer.EXPECT().Summarize(ctx, "s1", (*domainstudy.ConversationSummary)(nil), []domainstudy.Message{old}).
		Return(domainstudy.ConversationSummary{SessionID: "s1", Content: "## Progress\n- folded", CoversUntilMessageID: "m1"}, nil).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, nil).Once()
	f.llm.EXPECT().Chat(ctx, learningRequest(func(user string) bool {
		return strings.Contains(user, "- folded") && strings.Contains(user, "recent question") && !strings.Contains(user, "xxxx")
	})).Return(domainllm.ChatResponse{Content: validLearningSummaryPT, Model: "m"}, nil).Once()
	f.repo.EXPECT().Save(ctx, mock.MatchedBy(func(s domainstudy.LearningSummary) bool {
		return s.Fingerprint == domainstudy.LearningSummaryFingerprint("pt", "m2", nil, nil)
	})).Return(nil).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then the folded summary is used and never saved (the mock has no Save)
	require.NoError(t, err)
}

func TestGenerateLearningSummary_failsWithoutSaving_whenTheFoldFails(t *testing.T) {
	// Given an overflow whose fold fails
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	messages := []domainstudy.Message{
		{ID: "m1", SessionID: "s1", Role: domainstudy.RoleUser, Content: strings.Repeat("x", 9000)},
		{ID: "m2", SessionID: "s1", Role: domainstudy.RoleUser, Content: "recent"},
	}
	f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: "pt"}, nil).Once()
	f.conversations.EXPECT().Get(ctx, "s1").Return(earlierSummary, nil).Once()
	f.messages.EXPECT().ListAfter(ctx, "s1", "m3").Return(messages, nil).Once()
	f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.evidence.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
	f.window.EXPECT().Tokens().Return(8_000).Once()
	foldErr := errors.New("fold failed")
	f.summarizer.EXPECT().Summarize(ctx, "s1", &earlierSummary, messages[:1]).Return(domainstudy.ConversationSummary{}, foldErr).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.ErrorIs(t, err, foldErr)
}

func TestGenerateLearningSummary_failsBeforeAnyCall_forAnUnknownSession(t *testing.T) {
	// Given
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.sessions.EXPECT().GetByID(ctx, "ghost").Return(domainstudy.Session{}, domainstudy.ErrSessionNotFound).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "ghost")

	// Then
	require.ErrorIs(t, err, domainstudy.ErrSessionNotFound)
}

func TestGenerateLearningSummary_failsBeforeAnyCall_whenThereIsNothingToSummarize(t *testing.T) {
	// Given a session with only the tutor's opening message
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: "pt"}, nil).Once()
	f.conversations.EXPECT().Get(ctx, "s1").Return(domainstudy.ConversationSummary{}, domainstudy.ErrConversationSummaryNotFound).Once()
	f.messages.EXPECT().ListAfter(ctx, "s1", "").Return([]domainstudy.Message{
		{ID: "m1", SessionID: "s1", Role: domainstudy.RoleAssistant, Content: "Hi!"},
	}, nil).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.ErrorIs(t, err, domainstudy.ErrNothingToSummarize)
}

func TestGenerateLearningSummary_goesWithoutNotes_whenTheSearchFails(t *testing.T) {
	// Given a notes index that is not ready
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.expectInputs(ctx)
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, errors.New("index not ready")).Once()
	f.llm.EXPECT().Chat(ctx, learningRequest(func(user string) bool {
		return strings.Contains(user, "<note_excerpts>\n(none)\n</note_excerpts>")
	})).Return(domainllm.ChatResponse{Content: validLearningSummaryPT, Model: "m"}, nil).Once()
	f.repo.EXPECT().Save(ctx, mock.MatchedBy(func(s domainstudy.LearningSummary) bool { return s.SessionID == "s1" })).Return(nil).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.NoError(t, err)
}

func TestGenerateLearningSummary_failsWithoutACall_whenCancelledDuringTheNotesSearch(t *testing.T) {
	// Given a context cancelled while the notes are searched
	f := newLearningSummaryFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	f.expectInputs(ctx)
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).RunAndReturn(
		func(context.Context, string, []string) (domainknowledge.RetrievalResult, error) {
			cancel()
			return domainknowledge.RetrievalResult{}, context.Canceled
		}).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.ErrorIs(t, err, context.Canceled)
}

func TestGenerateLearningSummary_failsWithoutSaving_whenTheOutputIsInvalid(t *testing.T) {
	// Given a model answer without the required sections
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.expectInputs(ctx)
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, nil).Once()
	f.llm.EXPECT().Chat(ctx, learningRequest(func(string) bool { return true })).
		Return(domainllm.ChatResponse{Content: "## Concepts learned\n- LRU", Model: "m"}, nil).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.ErrorIs(t, err, domainstudy.ErrInvalidLearningSummary)
}

func TestGenerateLearningSummary_failsWithoutSaving_whenTheCallFails(t *testing.T) {
	// Given a provider failure
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.expectInputs(ctx)
	f.window.EXPECT().Tokens().Return(128_000).Once()
	f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, nil).Once()
	callErr := errors.New("provider down")
	f.llm.EXPECT().Chat(ctx, learningRequest(func(string) bool { return true })).Return(domainllm.ChatResponse{}, callErr).Once()

	// When
	_, err := f.service.GenerateLearningSummary(ctx, "s1")

	// Then
	require.ErrorIs(t, err, callErr)
}

func TestGenerateLearningSummary_reportsAFailedRead(t *testing.T) {
	readErr := errors.New("disk")
	tests := []struct {
		name   string
		expect func(f *learningSummaryFixture, ctx context.Context)
	}{
		{"profile", func(f *learningSummaryFixture, ctx context.Context) {
			f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, readErr).Once()
		}},
		{"earlier summary", func(f *learningSummaryFixture, ctx context.Context) {
			f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.conversations.EXPECT().Get(ctx, "s1").Return(domainstudy.ConversationSummary{}, readErr).Once()
		}},
		{"messages", func(f *learningSummaryFixture, ctx context.Context) {
			f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.conversations.EXPECT().Get(ctx, "s1").Return(earlierSummary, nil).Once()
			f.messages.EXPECT().ListAfter(ctx, "s1", "m3").Return(nil, readErr).Once()
		}},
		{"concepts", func(f *learningSummaryFixture, ctx context.Context) {
			f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.conversations.EXPECT().Get(ctx, "s1").Return(earlierSummary, nil).Once()
			f.messages.EXPECT().ListAfter(ctx, "s1", "m3").Return(learningMessages, nil).Once()
			f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, readErr).Once()
		}},
		{"evidence", func(f *learningSummaryFixture, ctx context.Context) {
			f.sessions.EXPECT().GetByID(ctx, "s1").Return(learningSession, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.conversations.EXPECT().Get(ctx, "s1").Return(earlierSummary, nil).Once()
			f.messages.EXPECT().ListAfter(ctx, "s1", "m3").Return(learningMessages, nil).Once()
			f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
			f.evidence.EXPECT().ListBySession(ctx, "s1").Return(nil, readErr).Once()
		}},
		{"save", func(f *learningSummaryFixture, ctx context.Context) {
			f.expectInputs(ctx)
			f.window.EXPECT().Tokens().Return(128_000).Once()
			f.notes.EXPECT().Retrieve(ctx, "s1", []string{"Cache eviction"}).Return(domainknowledge.RetrievalResult{}, nil).Once()
			f.llm.EXPECT().Chat(ctx, learningRequest(func(string) bool { return true })).
				Return(domainllm.ChatResponse{Content: validLearningSummaryPT, Model: "m"}, nil).Once()
			f.repo.EXPECT().Save(ctx, mock.MatchedBy(func(s domainstudy.LearningSummary) bool { return s.SessionID == "s1" })).Return(readErr).Once()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			f := newLearningSummaryFixture(t)
			ctx := context.Background()
			tt.expect(f, ctx)

			// When
			_, err := f.service.GenerateLearningSummary(ctx, "s1")

			// Then
			require.ErrorIs(t, err, readErr)
		})
	}
}

func (f *learningSummaryFixture) expectCurrentState(ctx context.Context, language, lastID string) {
	f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{AssistantLanguage: language}, nil).Once()
	var latest []domainstudy.Message
	if lastID != "" {
		latest = []domainstudy.Message{{ID: lastID, SessionID: "s1"}}
	}
	f.messages.EXPECT().ListPage(ctx, "s1", (*domainstudy.MessageCursor)(nil), 1).Return(latest, nil).Once()
	f.concepts.EXPECT().ListBySession(ctx, "s1").Return(learningConcepts, nil).Once()
	f.evidence.EXPECT().ListBySession(ctx, "s1").Return(learningEvidence, nil).Once()
}

func TestGetLearningSummary_returnsNothing_whenNoneWasGenerated(t *testing.T) {
	// Given
	f := newLearningSummaryFixture(t)
	ctx := context.Background()
	f.repo.EXPECT().Get(ctx, "s1").Return(domainstudy.LearningSummary{}, domainstudy.ErrLearningSummaryNotFound).Once()

	// When
	view, err := f.service.GetLearningSummary(ctx, "s1")

	// Then
	require.NoError(t, err)
	assert.Equal(t, domainstudy.LearningSummaryView{}, view)
}

func TestGetLearningSummary_flagsStaleExactlyWhenTheInputMoved(t *testing.T) {
	tests := []struct {
		name      string
		language  string
		lastID    string
		wantStale bool
	}{
		{"unchanged", "pt", "m5", false},
		{"new message", "pt", "m6", true},
		{"other language", "en", "m5", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given a summary written for language pt up to message m5
			f := newLearningSummaryFixture(t)
			ctx := context.Background()
			stored := domainstudy.LearningSummary{
				SessionID: "s1", Content: validLearningSummaryPT, Language: "pt",
				Fingerprint: domainstudy.LearningSummaryFingerprint("pt", "m5", learningConcepts, learningEvidence),
			}
			f.repo.EXPECT().Get(ctx, "s1").Return(stored, nil).Once()
			f.expectCurrentState(ctx, tt.language, tt.lastID)

			// When
			view, err := f.service.GetLearningSummary(ctx, "s1")

			// Then
			require.NoError(t, err)
			require.NotNil(t, view.Current)
			assert.Equal(t, stored, *view.Current)
			assert.Equal(t, tt.wantStale, view.Stale)
		})
	}
}

func TestGetLearningSummary_reportsAFailedRead(t *testing.T) {
	readErr := errors.New("disk")
	stored := domainstudy.LearningSummary{SessionID: "s1"}
	tests := []struct {
		name   string
		expect func(f *learningSummaryFixture, ctx context.Context)
	}{
		{"summary", func(f *learningSummaryFixture, ctx context.Context) {
			f.repo.EXPECT().Get(ctx, "s1").Return(domainstudy.LearningSummary{}, readErr).Once()
		}},
		{"profile", func(f *learningSummaryFixture, ctx context.Context) {
			f.repo.EXPECT().Get(ctx, "s1").Return(stored, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, readErr).Once()
		}},
		{"latest message", func(f *learningSummaryFixture, ctx context.Context) {
			f.repo.EXPECT().Get(ctx, "s1").Return(stored, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.messages.EXPECT().ListPage(ctx, "s1", (*domainstudy.MessageCursor)(nil), 1).Return(nil, readErr).Once()
		}},
		{"concepts", func(f *learningSummaryFixture, ctx context.Context) {
			f.repo.EXPECT().Get(ctx, "s1").Return(stored, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.messages.EXPECT().ListPage(ctx, "s1", (*domainstudy.MessageCursor)(nil), 1).Return(nil, nil).Once()
			f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, readErr).Once()
		}},
		{"evidence", func(f *learningSummaryFixture, ctx context.Context) {
			f.repo.EXPECT().Get(ctx, "s1").Return(stored, nil).Once()
			f.profiles.EXPECT().Load().Return(domainprofile.UserProfile{}, nil).Once()
			f.messages.EXPECT().ListPage(ctx, "s1", (*domainstudy.MessageCursor)(nil), 1).Return(nil, nil).Once()
			f.concepts.EXPECT().ListBySession(ctx, "s1").Return(nil, nil).Once()
			f.evidence.EXPECT().ListBySession(ctx, "s1").Return(nil, readErr).Once()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			f := newLearningSummaryFixture(t)
			ctx := context.Background()
			tt.expect(f, ctx)

			// When
			_, err := f.service.GetLearningSummary(ctx, "s1")

			// Then
			require.ErrorIs(t, err, readErr)
		})
	}
}
