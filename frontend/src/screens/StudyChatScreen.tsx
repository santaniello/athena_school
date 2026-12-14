import {
  Fragment,
  memo,
  startTransition,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { createPortal } from 'react-dom'
import type { ChangeEvent, KeyboardEvent, UIEvent } from 'react'
import { ArrowUp } from 'lucide-react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { AttemptHistoryDialog, type HistoryChallenge } from '@/components/attempt-history-dialog'
import { ExerciseOfferCard } from '@/components/exercise-offer-card'
import { QuizHistoryDialog, type HistoryQuiz } from '@/components/quiz/quiz-history-dialog'
import { QuizOfferCard } from '@/components/quiz/quiz-offer-card'
import { MindMapOfferCard } from '@/components/mindmap/mindmap-offer-card'
import { SessionMindMapCard } from '@/components/mindmap/session-mindmap-card'
import { SessionQuizCard } from '@/components/quiz/session-quiz-card'
import { SessionExerciseCard } from '@/components/session-exercise-card'
import { MessageBubble } from '@/components/message-bubble'
import { ThinkingIndicator } from '@/components/thinking-indicator'
import { SourceModeSelect } from '@/components/source-mode-select'
import { LocalSourcesStrip } from '@/components/local-sources-strip'
import { SessionUsageBar } from '@/components/session-usage-bar'
import { StartExamDialog } from '@/components/lab/start-exam-dialog'
import { LearningSummaryDialog } from '@/components/learning-summary-dialog'
import { ProgressDialog } from '@/components/progress-dialog'
import { SummaryDialog } from '@/components/summary-dialog'
import { SummaryMarker } from '@/components/summary-marker'
import { FindBar } from '@/components/find-bar'
import { ToastViewport, type ToastItem } from '@/components/toast'
import { getDraft, setDraft as setStoredDraft } from '@/lib/study-drafts'
import { useFindInPage } from '@/hooks/use-find-in-page'
import { useMessageHistory } from '@/hooks/use-message-history'
import {
  offerPendingMessage,
  toExamToStart,
  getOfferProfile,
  getPendingOffer,
  listSessionExercises,
  onExerciseOfferResolved,
  type ExamToStart,
  type ChallengeDifficulty,
  type ExerciseOffer,
  type SessionExerciseCard as ExerciseCard,
} from '@/lib/exercise'
import { FIND_IGNORE_PROPS } from '@/lib/find-in-page'
import {
  getPendingQuizOffer,
  getQuizOfferDifficulty,
  listSessionQuizzes,
  onQuizOfferResolved,
  type QuizDifficulty,
  type QuizOffer,
  type QuizSummary,
} from '@/lib/quiz'
import {
  getPendingMindMapOffer,
  onMindMapOfferResolved,
  listSessionMindMaps,
  type MindMapOffer,
  type MindMapSummary,
} from '@/lib/mindmap'
import {
  compactStudySession,
  getStudySessionSummary,
  getStudySessionUsage,
  onStudyChunk,
  onStudyCompactionFailed,
  onStudyContextCompacted,
  onStudyContextCompacting,
  onStudyContextLimitReached,
  onStudyContextLimitUnavailable,
  onStudyContextNormal,
  onStudyContextWarning,
  onStudyDone,
  onStudyError,
  onStudySources,
  requestOpeningTurn,
  resumeStudySession,
  sendStudyMessage,
  type SourceMode,
  type StudyContextEvent,
  type StudyMessage,
  type StudySessionUsage,
  type StudySource,
} from '@/lib/study'

interface StudyChatScreenProps {
  sessionId: string
  initialTopic: string
  // 'new' sessions request the opening turn immediately; 'resume' sessions
  // (picked from the sidebar tree) load their prior history instead.
  mode: 'new' | 'resume'
  // Resumed sessions hydrate their real topic from the backend, which may
  // differ from the sidebar's cached copy — this reports it up so the
  // AppShell topbar (which owns the title) can stay in sync.
  onTopicResolved?: (topic: string) => void
  // Starts a fresh session on the same topic/folder, offered by the
  // warning/blocked context-limit banners below. Owned by AppShell (see
  // specs/phases/phase-02-knowledge-engine/06-study-context-limits.md).
  onStartNewSession: () => void | Promise<void>
  startingNewSession: boolean
  // AppShell's topbar node the source-mode selector portals into, keeping
  // it out of the composer's textarea. Undefined/null (e.g. a standalone
  // render in tests) falls back to rendering it inline over the composer.
  sourceModeSlot?: HTMLElement | null
  // Opens the Sources panel at a citation's source document, at the exact
  // cited passage. Owned by AppShell (see spec 2.18 decision 11). Omitted
  // in contexts that never open the panel (e.g. this screen rendered
  // standalone, as in its own tests).
  onOpenCitation?: (source: StudySource) => void
  // The opening turn was requested: from now on this session is resumed, never
  // opened as a new one again.
  onOpeningTurnRequested?: (sessionId: string) => void
  // The user confirmed the rules of the accepted exercise's exam; the shell
  // opens the lab and brings the user back to this session.
  onStartExam: (exam: ExamToStart, sessionId: string) => void
  // Starts a quiz from a card of this session; the shell brings the user back here.
  onStartQuiz: (quizId: string, sessionId: string) => void
  // Opens a mind map from a card of this session; the shell brings the user back here.
  onOpenMindMap: (mindMapId: string, sessionId: string) => void
  // Called whenever the session's exercise, quiz or mind map cards change, so
  // the Session materials panel reads its lists again.
  onMaterialsChanged?: () => void
}

// ContextState mirrors the persisted study.ContextState the backend tracks
// per session (see StudyContextUsage in lib/study.ts).
type ContextState = 'normal' | 'warning' | 'blocked'

// A failed or empty fetch resolves to null so callers keep the previous
// totals — usage is informational and must never break the chat.
async function fetchSessionUsage(sessionId: string): Promise<StudySessionUsage | null> {
  try {
    return (await getStudySessionUsage(sessionId)) ?? null
  } catch {
    return null
  }
}

// The cursor of the session's current summary, or null when it could not be
// read or there is none — the marker then stays as it was, since it is
// informational and must never break the chat.
async function fetchSummaryCursor(sessionId: string): Promise<string | null> {
  try {
    const summary = await getStudySessionSummary(sessionId)
    return summary?.found ? summary.coversUntilMessageId : null
  } catch {
    return null
  }
}

// What the tutor offered the user: an architecture exercise, a quiz or a mind
// map, with the difficulty the choice starts from (a mind map has no choice).
// All are shown under the message that carried them and block the composer
// until resolved.
type PendingOffer =
  | { kind: 'exercise'; offer: ExerciseOffer; difficulty: ChallengeDifficulty }
  | { kind: 'quiz'; offer: QuizOffer; difficulty: QuizDifficulty }
  | { kind: 'mindmap'; offer: MindMapOffer }

// The session's pending offer, or null when there is none or it could not be
// read — the offer is an extra on top of the chat and must never break it. A
// session has at most one pending offer across all kinds, so the lookups run
// together and the first kind with an offer wins.
async function fetchPendingOffer(sessionId: string): Promise<PendingOffer | null> {
  try {
    // One failing lookup must not hide the offer another kind found.
    const settle = async <T,>(lookup: () => Promise<T | null>): Promise<T | null> => {
      try {
        return await lookup()
      } catch {
        return null
      }
    }
    const [exercise, quiz, mindMap] = await Promise.all([
      settle(() => getPendingOffer(sessionId)),
      settle(() => getPendingQuizOffer(sessionId)),
      settle(() => getPendingMindMapOffer(sessionId)),
    ])
    if (exercise) {
      return { kind: 'exercise', offer: exercise, difficulty: (await getOfferProfile()).difficulty }
    }
    if (quiz) return { kind: 'quiz', offer: quiz, difficulty: await getQuizOfferDifficulty() }
    if (mindMap) return { kind: 'mindmap', offer: mindMap }
    return null
  } catch {
    return null
  }
}

function contextTokensFrom(
  event: Pick<StudyContextEvent, 'usedTokens' | 'contextLength' | 'estimated'>,
) {
  return {
    usedTokens: event.usedTokens,
    contextLength: event.contextLength,
    estimated: event.estimated,
  }
}

// Error codes carried by StudyErrorEvent that mean the failure happened
// before the user message was persisted — see StudyErrorEvent.code in
// internal/interfaces/desktop/study.go.
const PRE_PERSISTENCE_ERROR_CODES = new Set([
  'context_limit_reached',
  'turn_in_progress',
  'budget_impossible',
  'message_too_large',
  'offer_pending',
])

// Of those, the codes whose rejection has no dedicated alert of its own (the
// blocked alert already explains context_limit_reached, and a turn already
// in progress needs no explanation): the user must be told why the message
// came back.
const REJECTION_MESSAGES: Record<string, string> = {
  budget_impossible:
    "This conversation no longer fits the model's context window, even summarized. Start a new session on the same topic to continue.",
  message_too_large:
    "This message is too long for the model's context window. Shorten it and try again.",
  offer_pending: 'Accept or decline the offer before sending another message.',
}

// A failure toast stays long enough to read; the compaction success notice
// has no timeout and stays until the user closes it.
const FAILURE_TOAST_MS = 10_000

interface ChatMessage {
  // Persisted id for resumed messages; client-generated for the optimistic
  // user message and the streamed assistant message until it is adopted.
  id: string
  // The list key: set once and never changed, so adopting the persisted id
  // does not remount the row.
  key: string
  // True while the id is client-generated and not yet the stored one.
  local?: boolean
  role: 'user' | 'assistant'
  content: string
  // Only ever set on a completed assistant message; undefined for the
  // opening turn (no retrieval) and for user messages.
  sources?: StudySource[]
}

function localMessage(role: ChatMessage['role'], content: string): ChatMessage {
  const id = crypto.randomUUID()
  return { id, key: id, local: true, role, content }
}

function toChatMessage(message: StudyMessage): ChatMessage {
  return {
    id: message.id,
    key: message.id,
    role: message.role as ChatMessage['role'],
    content: message.content,
    sources: message.sources,
  }
}

// One finished message plus, when the reply used local knowledge, its sources
// strip. Memoized so a finished message never re-renders while another one
// streams: its props only change if the message itself does.
const MessageRow = memo(function MessageRow({
  message,
  onOpenCitation,
}: {
  message: ChatMessage
  onOpenCitation?: (source: StudySource) => void
}) {
  if (message.role === 'assistant' && message.sources && message.sources.length > 0) {
    return (
      <div className="flex flex-col items-start gap-1">
        <MessageBubble
          role={message.role}
          content={message.content}
          sources={message.sources}
          onOpenCitation={onOpenCitation}
        />
        <LocalSourcesStrip sources={message.sources} onOpenCitation={onOpenCitation} />
      </div>
    )
  }
  return <MessageBubble role={message.role} content={message.content} />
})

// The in-flight assistant turn. It owns the accumulated text, so each chunk
// re-renders only this component instead of the whole screen. The parent
// pushes chunks through `registerPush` and keeps its own ref for the final
// text handed to study:done.
function StreamingTurn({
  sources,
  registerPush,
  onContentChange,
  compacting,
}: {
  sources: StudySource[]
  registerPush: (push: ((text: string) => void) | null) => void
  onContentChange: () => void
  compacting: boolean
}) {
  const [text, setText] = useState('')

  useEffect(() => {
    registerPush(setText)
    return () => registerPush(null)
  }, [registerPush])

  useEffect(() => {
    onContentChange()
  }, [text, onContentChange])

  if (!text) {
    return <ThinkingIndicator caption={compacting ? 'Summarizing earlier messages…' : undefined} />
  }
  return <MessageBubble role="assistant" content={text} isStreaming sources={sources} />
}

// How close to the bottom of the transcript the user has to be for it to
// count as "following along", and keep auto-scrolling with the stream.
const STICKY_BOTTOM_THRESHOLD_PX = 80

// How far above the transcript's top edge the sentinel counts as reached, so
// the next page of earlier messages starts loading before the user hits it.
const HISTORY_TRIGGER_MARGIN_PX = 200

// The chat-style Study Mode screen: exchange messages with the LLM, whose
// reply streams in over Wails events (see lib/study.ts) rather than
// arriving all at once. Session creation itself now happens in the sidebar
// tree (see study-folder-tree.tsx) — this screen only ever renders once a
// session already exists, either freshly started or resumed from history.
// See specs/phases/phase-01-desktop-mvp/06-study-mode.md and
// specs/phases/phase-01-desktop-mvp/10-study-folders.md.
function StudyChatScreen({
  sessionId,
  initialTopic,
  mode,
  onTopicResolved,
  onStartNewSession,
  startingNewSession,
  sourceModeSlot,
  onOpenCitation,
  onOpeningTurnRequested,
  onStartExam,
  onStartQuiz,
  onOpenMindMap,
  onMaterialsChanged,
}: StudyChatScreenProps) {
  const [sessionTopic, setSessionTopic] = useState(initialTopic)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [isStreaming, setIsStreaming] = useState(mode === 'new')
  // True from the mount of a resumed session until its history arrives or
  // fails. The screen is keyed by session, so the initial value is enough.
  const [loadingHistory, setLoadingHistory] = useState(mode === 'resume')
  const [sourceMode, setSourceMode] = useState<SourceMode>('notes')
  const [draft, setDraftState] = useState(() => getDraft(sessionId))
  // Mirrors every change into the per-session store so the text survives the
  // screen unmounting (see lib/study-drafts.ts).
  const setDraft = useCallback(
    (text: string) => {
      setDraftState(text)
      setStoredDraft(sessionId, text)
    },
    [sessionId],
  )
  const [error, setError] = useState<string | null>(null)
  // Persistent context-limit state, restored on resume and updated live by
  // the study:context-* events below — unlike `error`, never cleared by the
  // next handleSend. See
  // specs/phases/phase-02-knowledge-engine/06-study-context-limits.md.
  const [contextState, setContextState] = useState<ContextState>('normal')
  // Numeric context occupancy behind the meter; the unresolved-limit case
  // is contextLength === 0. Never fed from the accumulated usage below.
  const [contextTokens, setContextTokens] = useState({
    usedTokens: 0,
    contextLength: 0,
    estimated: false,
  })
  // Accumulated consumption of the session's completed LLM calls; null until
  // the first fetch resolves or when it failed (the bar then shows "—").
  const [sessionUsage, setSessionUsage] = useState<StudySessionUsage | null>(null)
  const [contextUnavailable, setContextUnavailable] = useState<string | null>(null)
  // True from study:context-compacting until the compaction succeeds or fails.
  const [compacting, setCompacting] = useState(false)
  // Short reason of the last failed compaction, shown by the blocked alert;
  // null when none failed since the last success (or after a reload).
  const [compactionFailure, setCompactionFailure] = useState<string | null>(null)
  const [toasts, setToasts] = useState<ToastItem[]>([])
  // The tutor's pending exercise offer (it blocks the composer until the user
  // accepts or declines) and, once accepted, the exercise it linked. See
  // specs/phases/phase-03-architecture-lab/14-ai-challenge-generation.md.
  const [pendingOffer, setPendingOffer] = useState<PendingOffer | null>(null)
  const offer = pendingOffer?.offer ?? null
  // The exercises accepted in this session, shown under the message that offered
  // them (spec 3.17). They live in the backend, so they are loaded on open.
  const [exerciseCards, setExerciseCards] = useState<ExerciseCard[]>([])
  // The quizzes accepted in this session, shown the same way (spec 3.23).
  const [quizCards, setQuizCards] = useState<QuizSummary[]>([])
  // The mind maps accepted in this session, shown the same way (spec 3.24).
  const [mindMapCards, setMindMapCards] = useState<MindMapSummary[]>([])
  const [historyFor, setHistoryFor] = useState<HistoryChallenge | null>(null)
  const [quizHistoryFor, setQuizHistoryFor] = useState<HistoryQuiz | null>(null)
  const [examRules, setExamRules] = useState<ExamToStart | null>(null)
  // The last message folded into the session's summary; empty when none. The
  // transcript shows a marker right after it.
  const [summaryCoversUntilId, setSummaryCoversUntilId] = useState('')
  const [summaryOpen, setSummaryOpen] = useState(false)
  const [progressOpen, setProgressOpen] = useState(false)
  const [learningSummaryOpen, setLearningSummaryOpen] = useState(false)
  // Mirrors contextState for event handlers subscribed once per session.
  const contextStateRef = useRef<ContextState>('normal')
  // Set when a study:compaction-failed arrives during a manual retry, so the
  // retry does not toast a second, generic failure on top of it.
  const retryFailureReportedRef = useRef(false)
  const streamingTextRef = useRef('')
  // Setter of the mounted StreamingTurn, if any; chunks are pushed through it.
  const streamPushRef = useRef<((text: string) => void) | null>(null)
  // Holds the sources emitted by "study:sources" for the turn currently in
  // flight, until "study:done" attaches them to the completed assistant
  // message and clears this back to empty.
  const pendingSourcesRef = useRef<StudySource[]>([])
  // Mirrors pendingSourcesRef as state, so the streaming bubble's own render
  // can resolve a citation before study:done — reading ref.current during
  // render is flagged by react-hooks/refs. onStudyDone still reads the ref
  // directly (a synchronous read, to attach sources to the persisted message
  // object); only the streaming bubble's render uses this state instead.
  const [streamingSources, setStreamingSources] = useState<StudySource[]>([])
  // Holds the draft text of the currently in-flight optimistic send, so a
  // study:error carrying a pre-persistence code (context_limit_reached,
  // turn_in_progress) can pop the optimistic bubble and restore it.
  const pendingSendRef = useRef<string | null>(null)
  // The unavailable notice shows at most once per mounted screen instance.
  const contextUnavailableShownRef = useRef(false)
  // Bumped by every study:context-* event. A usage snapshot fetched before a
  // newer event must not overwrite that event's state with older context.
  const contextVersionRef = useRef(0)
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  // A restored draft may span several lines: grow the textarea to fit it.
  useEffect(() => {
    const el = textareaRef.current
    if (el && el.value) el.style.height = `${el.scrollHeight}px`
  }, [])
  const transcriptRef = useRef<HTMLDivElement>(null)
  // Starts pinned so a resumed session opens on its most recent message.
  const followTranscriptRef = useRef(true)
  // Tracks the sessionId already sent to requestOpeningTurn, so React 18
  // StrictMode's dev-only double-invoke of this effect (mount → cleanup →
  // mount) doesn't fire two independent LLM generations for one session.
  const openingTurnRequestedRef = useRef<string | null>(null)
  // Empty element at the top of the transcript, watched to load earlier messages.
  const sentinelRef = useRef<HTMLDivElement>(null)
  // Scroll metrics captured just before an older page is prepended, consumed
  // by the layout effect below to keep the viewport on the same message.
  const pendingPrependRef = useRef<{ scrollHeight: number; scrollTop: number } | null>(null)
  const firstMessageIdRef = useRef<string | undefined>(undefined)
  // The session this screen currently displays, updated in a layout effect so
  // it already holds the new id when the commit that switched sessions ends —
  // before any response of the previous session can resolve.
  const currentSessionIdRef = useRef(sessionId)
  // Each read of the pending offer or of the mind map cards takes a number, and
  // a resolution (accept, decline, gone) takes one too: only the latest wins,
  // so a slow answer that left before it cannot bring back what was resolved.
  const offerVersionRef = useRef(0)
  const mindMapCardsVersionRef = useRef(0)
  const exerciseCardsVersionRef = useRef(0)
  const quizCardsVersionRef = useRef(0)
  useLayoutEffect(() => {
    currentSessionIdRef.current = sessionId
  }, [sessionId])

  // Older pages are added above the existing messages; one already shown
  // (same id) is skipped.
  const prependPage = useCallback((page: StudyMessage[]) => {
    const el = transcriptRef.current
    if (el) pendingPrependRef.current = { scrollHeight: el.scrollHeight, scrollTop: el.scrollTop }
    setMessages((previous) => {
      const known = new Set(previous.map((message) => message.id))
      const fresh = page.filter((message) => !known.has(message.id)).map(toChatMessage)
      return fresh.length === 0 ? previous : [...fresh, ...previous]
    })
  }, [])
  const {
    hasMore: hasEarlierMessages,
    status: earlierStatus,
    error: earlierError,
    start: startHistory,
    loadOlder: loadEarlierMessages,
  } = useMessageHistory(sessionId, prependPage)

  // Jumping to a match must not be undone by the follow-the-bottom scroll.
  const stopFollowingTranscript = useCallback(() => {
    followTranscriptRef.current = false
  }, [])
  const find = useFindInPage({ containerRef: transcriptRef, onNavigate: stopFollowingTranscript })
  const { isOpen: findOpen, open: openFind, close: closeFindBar } = find

  const closeFind = useCallback(() => {
    closeFindBar()
    textareaRef.current?.focus()
  }, [closeFindBar])

  // Ctrl+F (Cmd+F on macOS) opens the find bar instead of the webview's own.
  useEffect(() => {
    function handleKeyDown(event: globalThis.KeyboardEvent) {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'f') {
        event.preventDefault()
        openFind()
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [openFind])

  // A search covers the whole conversation, so while the bar is open every
  // earlier page is fetched, one after another (status goes loading -> idle
  // between pages). A failed page stops the chain; Retry or closing resets it.
  useEffect(() => {
    if (findOpen && hasEarlierMessages && earlierStatus === 'idle') void loadEarlierMessages()
  }, [findOpen, hasEarlierMessages, earlierStatus, loadEarlierMessages])

  // Fetched on resume and again when a turn ends (study:done / study:error):
  // a failed turn may still have recorded its embedding / HyDE calls.
  const refreshSessionUsage = useCallback(() => {
    const versionAtRequest = contextVersionRef.current
    void fetchSessionUsage(sessionId).then((usage) => {
      if (!usage) return
      setSessionUsage(usage)
      if (contextVersionRef.current !== versionAtRequest) return
      // The persisted context is the source of truth after a turn:
      // study:context-* events only fire on state transitions, so a turn
      // that stays "normal" would otherwise leave the meter stale.
      setContextState(usage.context.state)
      setContextTokens(contextTokensFrom(usage.context))
    })
  }, [sessionId])

  // A reply streamed in this screen has a client-made id until the session is
  // opened again; the offer names the stored one, so the last assistant message
  // still holding a client-made id takes it and the cards can hang under it.
  // The row keeps its key, so it is not remounted.
  const adoptMessageId = useCallback((messageId: string) => {
    setMessages((previous) => {
      if (previous.some((message) => message.id === messageId)) return previous
      const index = previous.findLastIndex((message) => message.role === 'assistant')
      if (index === -1 || !previous[index].local) return previous
      return previous.map((message, i) =>
        i === index ? { ...message, id: messageId, local: false } : message,
      )
    })
  }, [])

  const clearOffer = useCallback(() => {
    offerVersionRef.current += 1
    setPendingOffer(null)
  }, [])

  // No offer found keeps what is shown, unless the caller knows the one shown
  // was resolved (dropWhenGone): then it goes.
  const refreshPendingOffer = useCallback(
    (dropWhenGone = false) => {
      const version = ++offerVersionRef.current
      void fetchPendingOffer(sessionId).then((pending) => {
        if (currentSessionIdRef.current !== sessionId) return
        if (offerVersionRef.current !== version) return
        if (!pending) {
          if (dropWhenGone) setPendingOffer(null)
          return
        }
        setPendingOffer(pending)
        adoptMessageId(pending.offer.messageId)
      })
    },
    [sessionId, adoptMessageId],
  )

  // A failed read keeps the cards as they were: they are an extra and must
  // never break the chat.
  const refreshExerciseCards = useCallback(
    (reportFailure = false) => {
      // Only the latest read counts: an older one answering late must not
      // replace the cards a newer one brought.
      const version = ++exerciseCardsVersionRef.current
      void listSessionExercises(sessionId)
        .then((cards) => {
          if (currentSessionIdRef.current !== sessionId) return
          if (exerciseCardsVersionRef.current === version) setExerciseCards(cards)
        })
        .catch(() => {
          if (reportFailure && currentSessionIdRef.current === sessionId) {
            setError(
              'The exercise was added, but its card could not be loaded. Reopen the session.',
            )
          }
        })
    },
    [sessionId],
  )

  // Same rule for the quiz cards: a failed read keeps them as they were.
  const refreshQuizCards = useCallback(() => {
    const version = ++quizCardsVersionRef.current
    void listSessionQuizzes(sessionId)
      .then((cards) => {
        if (currentSessionIdRef.current !== sessionId) return
        if (quizCardsVersionRef.current === version) setQuizCards(cards)
      })
      .catch(() => {})
  }, [sessionId])

  // Same rule for the mind map cards: a failed read keeps them as they were.
  const refreshMindMapCards = useCallback(() => {
    const version = ++mindMapCardsVersionRef.current
    void listSessionMindMaps(sessionId)
      .then((cards) => {
        if (currentSessionIdRef.current !== sessionId) return
        if (mindMapCardsVersionRef.current === version) setMindMapCards(cards)
      })
      .catch(() => {})
  }, [sessionId])

  // The materials panel lists the same cards: tell it when they change. The
  // first run (mount) is skipped, since the panel loads its own lists then.
  const materialsMountedRef = useRef(false)
  useEffect(() => {
    if (!materialsMountedRef.current) {
      materialsMountedRef.current = true
      return
    }
    onMaterialsChanged?.()
    // Only a change of the cards reports; a new callback identity must not.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [exerciseCards, quizCards, mindMapCards])

  const registerStreamPush = useCallback((push: ((text: string) => void) | null) => {
    streamPushRef.current = push
    // Replays chunks that arrived before the turn mounted: sendStudyMessage is
    // invoked before StreamingTurn's effect registers, and the binding may
    // already have emitted study:chunk by then.
    if (push) push(streamingTextRef.current)
  }, [])

  useEffect(() => {
    contextStateRef.current = contextState
  }, [contextState])

  const pushToast = useCallback((tone: ToastItem['tone'], message: string, durationMs?: number) => {
    setToasts((previous) => [...previous, { id: crypto.randomUUID(), tone, message, durationMs }])
  }, [])

  const dismissToast = useCallback((id: string) => {
    setToasts((previous) => previous.filter((toast) => toast.id !== id))
  }, [])

  function clearContextUnavailable() {
    contextUnavailableShownRef.current = false
    setContextUnavailable(null)
  }

  // Keeps the newest content in view as messages arrive and the answer
  // streams in — but only while the user is still parked at the bottom, so
  // scrolling up to re-read an earlier explanation isn't yanked back down by
  // the next chunk. StreamingTurn calls this on every chunk.
  const scrollToBottomIfFollowing = useCallback(() => {
    const el = transcriptRef.current
    if (!el || !followTranscriptRef.current) return
    el.scrollTop = el.scrollHeight
  }, [])

  // A prepended page must leave the viewport on the message the user was
  // reading, and must never drag them to the bottom; everything else (the
  // initial hydration, a sent message, the stream) follows the bottom.
  useLayoutEffect(() => {
    const pending = pendingPrependRef.current
    pendingPrependRef.current = null
    const firstId = messages[0]?.id
    const previousFirstId = firstMessageIdRef.current
    firstMessageIdRef.current = firstId
    const el = transcriptRef.current
    if (pending && el && previousFirstId !== undefined && firstId !== previousFirstId) {
      el.scrollTop = pending.scrollTop + (el.scrollHeight - pending.scrollHeight)
      return
    }
    scrollToBottomIfFollowing()
  }, [messages, scrollToBottomIfFollowing])

  // Loads the next older page whenever the sentinel is in view. The observer
  // is re-created after every load (status goes loading -> idle), which makes
  // it report the sentinel's current visibility again: a page too short to
  // push the sentinel out of view keeps loading without any scroll event. It
  // is not armed after a failure, so only the Retry button asks again.
  useEffect(() => {
    const sentinel = sentinelRef.current
    if (!sentinel || !hasEarlierMessages || earlierStatus !== 'idle') return
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) void loadEarlierMessages()
      },
      { root: transcriptRef.current, rootMargin: `${HISTORY_TRIGGER_MARGIN_PX}px 0px 0px 0px` },
    )
    observer.observe(sentinel)
    return () => observer.disconnect()
  }, [hasEarlierMessages, earlierStatus, loadEarlierMessages])

  // Focuses the reply textarea as soon as the chat view mounts, so the user
  // can start typing immediately instead of clicking into it first.
  useEffect(() => {
    textareaRef.current?.focus()
  }, [])

  useEffect(() => {
    if (mode === 'new') {
      if (openingTurnRequestedRef.current === sessionId) return
      openingTurnRequestedRef.current = sessionId
      onOpeningTurnRequested?.(sessionId)
      requestOpeningTurn(sessionId, initialTopic).catch((err: unknown) => {
        setIsStreaming(false)
        setError(err instanceof Error ? err.message : 'Failed to start the session.')
      })
      return
    }
    resumeStudySession(sessionId)
      .then((history) => {
        if (currentSessionIdRef.current !== sessionId) return
        setSessionTopic(history.session.topic)
        onTopicResolved?.(history.session.topic)
        setContextState(history.session.context.state)
        setContextTokens({
          usedTokens: history.session.context.usedTokens,
          contextLength: history.session.context.contextLength,
          estimated: history.session.context.estimated,
        })
        refreshSessionUsage()
        refreshPendingOffer()
        refreshExerciseCards()
        refreshQuizCards()
        refreshMindMapCards()
        startHistory(history.hasMore, history.nextCursor)
        // Rendering a long history (markdown of every message) is the slow
        // part of opening a session. As a transition it is rendered in
        // slices, so the loading indicator keeps animating until the whole
        // history is committed in one go.
        startTransition(() => {
          setMessages(history.messages.map(toChatMessage))
          setSummaryCoversUntilId(history.summaryCoversUntilMessageId)
          setLoadingHistory(false)
        })
      })
      .catch((err: unknown) => {
        if (currentSessionIdRef.current !== sessionId) return
        setLoadingHistory(false)
        setError(err instanceof Error ? err.message : 'Failed to load the session.')
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sessionId])

  // An offer accepted in an earlier instance of this chat (the user left before
  // the map, the challenge or the quiz was ready) ends with nobody to hear the accept's
  // answer: the backend says so, and what the chat shows is read again.
  useEffect(() => {
    const offMindMap = onMindMapOfferResolved((event) => {
      if (event.sessionId !== sessionId) return
      refreshPendingOffer(true)
      refreshMindMapCards()
    })
    const offExercise = onExerciseOfferResolved((event) => {
      if (event.sessionId !== sessionId) return
      refreshPendingOffer(true)
      refreshExerciseCards()
    })
    const offQuiz = onQuizOfferResolved((event) => {
      if (event.sessionId !== sessionId) return
      refreshPendingOffer(true)
      refreshQuizCards()
    })
    return () => {
      offMindMap()
      offExercise()
      offQuiz()
    }
  }, [sessionId, refreshPendingOffer, refreshMindMapCards, refreshExerciseCards, refreshQuizCards])

  // Subscribed on mount, not gated on any streaming flag: the
  // "study:chunk"/"study:done" events for a session's opening turn are
  // emitted by the Go binding *before* requestOpeningTurn's own promise
  // resolves (it blocks until the whole stream finishes, then returns).
  // Every event carries a sessionId; one whose sessionId doesn't match the
  // session this screen instance displays is ignored, so a stale listener
  // from a just-abandoned session can never bleed into this one.
  useEffect(() => {
    const offChunk = onStudyChunk((event) => {
      if (event.sessionId !== sessionId) return
      streamingTextRef.current += event.content
      streamPushRef.current?.(streamingTextRef.current)
    })
    const offDone = onStudyDone((event) => {
      if (event.sessionId !== sessionId) return
      const content = streamingTextRef.current
      streamingTextRef.current = ''
      const sources = pendingSourcesRef.current
      pendingSourcesRef.current = []
      setStreamingSources([])
      pendingSendRef.current = null
      setMessages((previous) => [...previous, { ...localMessage('assistant', content), sources }])
      setIsStreaming(false)
      setCompacting(false)
      refreshSessionUsage()
      refreshPendingOffer()
    })
    const offError = onStudyError((event) => {
      if (event.sessionId !== sessionId) return
      streamingTextRef.current = ''
      setIsStreaming(false)
      setCompacting(false)
      refreshSessionUsage()
      // A pre-persistence error (the turn was rejected before the user
      // message was ever saved) only applies to a send actually in flight —
      // an opening turn never sets pendingSendRef, so it falls through to
      // the normal error path below with nothing to reconcile.
      if (PRE_PERSISTENCE_ERROR_CODES.has(event.code) && pendingSendRef.current !== null) {
        const restored = pendingSendRef.current
        pendingSendRef.current = null
        setMessages((previous) => previous.slice(0, -1))
        setDraft(restored)
        const rejection = REJECTION_MESSAGES[event.code]
        if (rejection) setError(rejection)
        if (event.code === 'offer_pending') refreshPendingOffer()
        return
      }
      pendingSendRef.current = null
      setError(event.message)
    })
    const offSources = onStudySources((event) => {
      if (event.sessionId !== sessionId) return
      pendingSourcesRef.current = event.sources
      setStreamingSources(event.sources)
    })
    const offContextNormal = onStudyContextNormal((event) => {
      if (event.sessionId !== sessionId) return
      contextVersionRef.current += 1
      setContextState('normal')
      setContextTokens(contextTokensFrom(event))
      clearContextUnavailable()
    })
    const offContextWarning = onStudyContextWarning((event) => {
      if (event.sessionId !== sessionId) return
      contextVersionRef.current += 1
      setContextState('warning')
      setContextTokens(contextTokensFrom(event))
      clearContextUnavailable()
    })
    const offContextLimitReached = onStudyContextLimitReached((event) => {
      if (event.sessionId !== sessionId) return
      contextVersionRef.current += 1
      setContextState('blocked')
      setContextTokens(contextTokensFrom(event))
      clearContextUnavailable()
    })
    const offContextLimitUnavailable = onStudyContextLimitUnavailable((event) => {
      if (event.sessionId !== sessionId) return
      if (contextUnavailableShownRef.current) return
      contextUnavailableShownRef.current = true
      setContextUnavailable(event.message)
    })
    const offCompacting = onStudyContextCompacting((event) => {
      if (event.sessionId !== sessionId) return
      setCompacting(true)
    })
    const offCompacted = onStudyContextCompacted((event) => {
      if (event.sessionId !== sessionId) return
      contextVersionRef.current += 1
      setCompacting(false)
      setCompactionFailure(null)
      setContextState('normal')
      setContextTokens({
        usedTokens: event.usedTokens,
        contextLength: event.contextLength,
        estimated: true,
      })
      pushToast('info', 'Older messages were summarized to keep the conversation going')
      void fetchSummaryCursor(sessionId).then((cursor) => {
        if (cursor !== null && currentSessionIdRef.current === sessionId) {
          setSummaryCoversUntilId(cursor)
        }
      })
      // The persisted state is the source of truth (a compacted prompt can
      // still sit above 80% on a tiny window).
      refreshSessionUsage()
    })
    const offCompactionFailed = onStudyCompactionFailed((event) => {
      if (event.sessionId !== sessionId) return
      retryFailureReportedRef.current = true
      setCompacting(false)
      setCompactionFailure(event.reason)
      const continuation =
        contextStateRef.current === 'blocked' ? '' : ' Continuing with the full history.'
      pushToast(
        'warning',
        `Could not summarize the conversation (${event.reason}).${continuation}`,
        FAILURE_TOAST_MS,
      )
    })

    // First use of Wails runtime events in this codebase: EventsOn returns
    // its own unsubscribe function, which must run on unmount to avoid
    // leaking a listener.
    return () => {
      offChunk()
      offDone()
      offError()
      offSources()
      offContextNormal()
      offContextWarning()
      offContextLimitReached()
      offContextLimitUnavailable()
      offCompacting()
      offCompacted()
      offCompactionFailed()
    }
  }, [
    sessionId,
    setDraft,
    refreshSessionUsage,
    refreshPendingOffer,
    refreshExerciseCards,
    refreshQuizCards,
    refreshMindMapCards,
    pushToast,
  ])

  // The blocked alert's primary action: compaction progress and outcome come
  // back as events; a rejection without a failure event (nothing to compact,
  // a turn in progress) still needs to reach the user.
  async function handleRetryCompaction() {
    retryFailureReportedRef.current = false
    try {
      await compactStudySession(sessionId)
    } catch (err) {
      setCompacting(false)
      if (!retryFailureReportedRef.current) {
        pushToast(
          'warning',
          err instanceof Error ? err.message : 'Could not compact the conversation.',
          FAILURE_TOAST_MS,
        )
      }
    }
    refreshSessionUsage()
  }

  async function handleSend() {
    const content = draft.trim()
    if (!content || offer) return
    pendingSendRef.current = content
    setMessages((previous) => [...previous, localMessage('user', content)])
    setDraft('')
    setError(null)
    setIsStreaming(true)
    // The textarea's grown height is set directly on the DOM node (see
    // handleDraftChange), so clearing the draft alone wouldn't shrink it
    // back — 'auto' lets the CSS min-height take back over.
    if (textareaRef.current) textareaRef.current.style.height = 'auto'
    try {
      await sendStudyMessage(sessionId, sessionTopic, content, sourceMode)
    } catch (err) {
      setIsStreaming(false)
      setError(err instanceof Error ? err.message : 'Failed to send the message.')
    }
  }

  // Grows the textarea to fit its content, ChatGPT/Claude-style, instead of
  // staying a fixed height with an internal scrollbar — the icon buttons
  // docked at its bottom corners (see the JSX below) track along for free,
  // since they're positioned relative to this same element's box.
  function handleDraftChange(event: ChangeEvent<HTMLTextAreaElement>) {
    setDraft(event.target.value)
    const el = event.target
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight}px`
  }

  // Re-arms (or releases) the auto-scroll above whenever the user moves the
  // transcript by hand. Programmatic scrollTop writes fire this too, which is
  // harmless: they land at the bottom, so the flag just stays on.
  function handleTranscriptScroll(event: UIEvent<HTMLDivElement>) {
    const el = event.currentTarget
    const distanceFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight
    followTranscriptRef.current = distanceFromBottom <= STICKY_BOTTOM_THRESHOLD_PX
  }

  function handleDraftKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Enter' || event.shiftKey) return
    event.preventDefault()
    if (!draft.trim() || isStreaming || offer) return
    void handleSend()
  }

  const summaryMarkerIndex = summaryCoversUntilId
    ? messages.findIndex((message) => message.id === summaryCoversUntilId)
    : -1
  const summaryMarker = (
    <div className="contents" {...FIND_IGNORE_PROPS}>
      <SummaryMarker />
    </div>
  )

  // The summary belongs to the whole session, so its button lives with the
  // other session-level controls, to the left of the source-mode selector. It
  // stays visible but disabled until a compaction creates the summary.
  const sessionControls = (
    <div className="flex items-center gap-2">
      <Button
        variant="outline"
        size="sm"
        disabled={!summaryCoversUntilId}
        onClick={() => setSummaryOpen(true)}
      >
        View summary
      </Button>
      <Button variant="outline" size="sm" onClick={() => setLearningSummaryOpen(true)}>
        Learning summary
      </Button>
      <Button variant="outline" size="sm" onClick={() => setProgressOpen(true)}>
        Session progress
      </Button>
      <SourceModeSelect value={sourceMode} onValueChange={setSourceMode} disabled={isStreaming} />
    </div>
  )

  return (
    <div className="flex h-full w-full flex-col gap-3">
      <ToastViewport toasts={toasts} onDismiss={dismissToast} />
      <SummaryDialog
        open={summaryOpen}
        sessionId={sessionId}
        onClose={() => setSummaryOpen(false)}
      />
      <LearningSummaryDialog
        open={learningSummaryOpen}
        sessionId={sessionId}
        isStreaming={isStreaming}
        onClose={() => setLearningSummaryOpen(false)}
      />
      <ProgressDialog
        open={progressOpen}
        sessionId={sessionId}
        isStreaming={isStreaming}
        onClose={() => setProgressOpen(false)}
      />
      <StartExamDialog
        challenge={examRules}
        onCancel={() => setExamRules(null)}
        onConfirm={() => {
          if (!examRules) return
          setExamRules(null)
          onStartExam(examRules, sessionId)
        }}
      />
      <AttemptHistoryDialog challenge={historyFor} onClose={() => setHistoryFor(null)} />
      <QuizHistoryDialog quiz={quizHistoryFor} onClose={() => setQuizHistoryFor(null)} />
      <SessionUsageBar context={{ state: contextState, ...contextTokens }} usage={sessionUsage} />
      {findOpen && (
        <FindBar
          query={find.query}
          matchCount={find.matchCount}
          activeIndex={find.activeIndex}
          loadingHistory={hasEarlierMessages && earlierStatus === 'loading'}
          historyError={earlierStatus === 'error' ? earlierError : null}
          inputRef={find.inputRef}
          onQueryChange={find.setQuery}
          onNext={find.next}
          onPrev={find.prev}
          onClose={closeFind}
        />
      )}
      <div
        ref={transcriptRef}
        onScroll={handleTranscriptScroll}
        role="log"
        aria-label="Conversation"
        className="thin-scroll flex min-h-0 flex-1 transform-gpu flex-col gap-3 overflow-y-auto pr-2 [overflow-anchor:none]"
      >
        {hasEarlierMessages && (
          <div
            ref={sentinelRef}
            aria-live="polite"
            {...FIND_IGNORE_PROPS}
            className="flex min-h-px shrink-0 justify-center text-xs text-muted-foreground"
          >
            {earlierStatus === 'loading' && <span>Loading earlier messages…</span>}
            {earlierStatus === 'error' && (
              <div className="flex items-center gap-2">
                <span>{earlierError}</span>
                <Button variant="outline" size="sm" onClick={() => void loadEarlierMessages()}>
                  Retry
                </Button>
              </div>
            )}
          </div>
        )}
        {loadingHistory && <ThinkingIndicator caption="Loading conversation…" />}
        {/* A summarized message older than the loaded page is not in the list:
            the marker then sits above the first loaded message. */}
        {summaryCoversUntilId && summaryMarkerIndex === -1 && summaryMarker}
        {messages.map((message, index) => (
          <Fragment key={message.key}>
            <MessageRow message={message} onOpenCitation={onOpenCitation} />
            {exerciseCards
              .filter((card) => card.messageId === message.id)
              .map((card) => (
                <SessionExerciseCard
                  key={card.sessionExerciseId}
                  card={card}
                  onStart={(started) => setExamRules(toExamToStart(started))}
                  onHistory={(viewed) =>
                    setHistoryFor({ id: viewed.challengeId, title: viewed.title })
                  }
                />
              ))}
            {quizCards
              .filter((card) => card.messageId === message.id)
              .map((card) => (
                <SessionQuizCard
                  key={card.id}
                  quiz={card}
                  onStart={(started) => onStartQuiz(started.id, sessionId)}
                  onHistory={(viewed) =>
                    setQuizHistoryFor({ id: viewed.id, title: viewed.sessionTitle })
                  }
                />
              ))}
            {mindMapCards
              .filter((card) => card.messageId === message.id)
              .map((card) => (
                <SessionMindMapCard
                  key={card.id}
                  mindMap={card}
                  onOpen={(opened) => onOpenMindMap(opened.id, sessionId)}
                />
              ))}
            {pendingOffer?.offer.messageId === message.id &&
              !isStreaming &&
              (pendingOffer.kind === 'exercise' ? (
                <ExerciseOfferCard
                  offerId={pendingOffer.offer.id}
                  defaultDifficulty={pendingOffer.difficulty}
                  topic={sessionTopic}
                  onAccepted={() => {
                    clearOffer()
                    refreshExerciseCards(true)
                  }}
                  onDeclined={() => clearOffer()}
                  onGone={() => {
                    clearOffer()
                    refreshExerciseCards()
                  }}
                />
              ) : pendingOffer.kind === 'quiz' ? (
                <QuizOfferCard
                  offerId={pendingOffer.offer.id}
                  defaultDifficulty={pendingOffer.difficulty}
                  onAccepted={(quiz) => {
                    clearOffer()
                    quizCardsVersionRef.current += 1
                    setQuizCards((current) => [
                      ...current.filter((card) => card.id !== quiz.id),
                      quiz,
                    ])
                  }}
                  onDeclined={() => clearOffer()}
                  onGone={() => {
                    clearOffer()
                    refreshQuizCards()
                  }}
                />
              ) : (
                <MindMapOfferCard
                  offerId={pendingOffer.offer.id}
                  onAccepted={(mindMap) => {
                    clearOffer()
                    mindMapCardsVersionRef.current += 1
                    setMindMapCards((current) => [
                      ...current.filter((card) => card.id !== mindMap.id),
                      mindMap,
                    ])
                  }}
                  onDeclined={() => clearOffer()}
                  onGone={() => {
                    clearOffer()
                    refreshMindMapCards()
                  }}
                />
              ))}
            {index === summaryMarkerIndex && summaryMarker}
          </Fragment>
        ))}
        {isStreaming && (
          <StreamingTurn
            sources={streamingSources}
            registerPush={registerStreamPush}
            onContentChange={scrollToBottomIfFollowing}
            compacting={compacting}
          />
        )}
      </div>
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {contextState === 'warning' && (
        <Alert>
          <AlertDescription className="text-orange-600 dark:text-orange-400">
            This session is approaching the model&apos;s context limit. Older messages will be
            summarized automatically when you send your next message.
          </AlertDescription>
        </Alert>
      )}
      {contextState === 'blocked' && (
        <Alert variant="destructive">
          <AlertDescription className="flex items-center justify-between gap-3">
            <span>
              {compactionFailure
                ? `Could not compact the conversation (${compactionFailure}). Try again.`
                : 'Could not compact the conversation. Try again.'}
            </span>
            <span className="flex shrink-0 gap-2">
              <Button
                size="sm"
                disabled={compacting || isStreaming}
                onClick={() => void handleRetryCompaction()}
              >
                {compacting ? 'Compacting…' : 'Try to compact again'}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={startingNewSession}
                onClick={() => void onStartNewSession()}
              >
                Start new session
              </Button>
            </span>
          </AlertDescription>
        </Alert>
      )}
      {contextUnavailable && (
        <Alert>
          <AlertDescription className="flex items-center justify-between gap-3">
            <span>{contextUnavailable}</span>
            <Button size="sm" variant="ghost" onClick={() => setContextUnavailable(null)}>
              Dismiss
            </Button>
          </AlertDescription>
        </Alert>
      )}
      {/* Prefers AppShell's topbar slot (see its sourceModeSlot state) so the
          selector sits at the top of the page instead of floating over the
          composer; falls back to the composer when no slot is given (e.g.
          this screen rendered standalone, as in its own tests). */}
      {sourceModeSlot && createPortal(sessionControls, sourceModeSlot)}
      <div className="relative">
        <Textarea
          ref={textareaRef}
          value={draft}
          onChange={handleDraftChange}
          onKeyDown={handleDraftKeyDown}
          placeholder={offer ? offerPendingMessage() : 'Type your answer...'}
          disabled={offer !== null}
          className="min-h-24 max-h-[200px] resize-none overflow-y-auto pb-11"
        />
        {!sourceModeSlot && <div className="absolute bottom-2 left-2">{sessionControls}</div>}
        <div className="absolute right-2 bottom-2 flex items-center gap-2">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                size="icon-sm"
                aria-label="Send"
                disabled={!draft.trim() || isStreaming || offer !== null}
                onClick={() => void handleSend()}
              >
                <ArrowUp className="size-4" aria-hidden="true" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Send message</TooltipContent>
          </Tooltip>
        </div>
      </div>
    </div>
  )
}

export default StudyChatScreen
