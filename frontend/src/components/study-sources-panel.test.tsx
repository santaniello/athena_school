import { describe, expect, it, vi } from 'vitest'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ComponentProps } from 'react'
import { StudySourcesPanel } from './study-sources-panel'
import { listSessionMindMaps } from '@/lib/mindmap'
import { listSessionQuizzes } from '@/lib/quiz'
import { listSessionExercises } from '@/lib/exercise'
import { getSessionSourceDocument, listSessionSources, removeSessionSource } from '@/lib/sources'
import {
  confirmImport,
  downloadExampleNote,
  onIngestDone,
  onIngestError,
  onIngestProgress,
  pickNotesFile,
  previewImport,
  previewLinkImport,
  confirmLinkImport,
  type ImportPreview,
  type IngestSummary,
} from '@/lib/ingest'

// The mind map, quiz and lab lists the panel also loads: empty unless a test
// says otherwise.
vi.mock('@/lib/mindmap', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/mindmap')>()),
  listSessionMindMaps: vi.fn(() => Promise.resolve([])),
}))
vi.mock('@/lib/quiz', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/quiz')>()),
  listSessionQuizzes: vi.fn(() => Promise.resolve([])),
}))
vi.mock('@/lib/exercise', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/exercise')>()),
  listSessionExercises: vi.fn(() => Promise.resolve([])),
}))
// The Start Exam dialog reads the pass score.
vi.mock('@/lib/passScore', () => ({ getPassScore: vi.fn(() => Promise.resolve(7)) }))

vi.mock('@/lib/sources', () => ({
  listSessionSources: vi.fn(),
  removeSessionSource: vi.fn(),
  getSessionSourceDocument: vi.fn(),
}))

vi.mock('@/lib/ingest', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/ingest')>()
  return {
    ...original,
    pickNotesFile: vi.fn(),
    downloadExampleNote: vi.fn(),
    previewImport: vi.fn(),
    previewLinkImport: vi.fn(),
    confirmLinkImport: vi.fn(),
    // Overridden (not spread from the real module) purely so a stray call
    // from IngestProgressDialog's own importFile branch — never reached
    // once Add always provides formattedContent after approval — can
    // never hit the real, unmocked Wails binding.
    importFile: vi.fn(),
    confirmImport: vi.fn(),
    onIngestProgress: vi.fn(),
    onIngestDone: vi.fn(),
    onIngestError: vi.fn(),
    // Stubbed for the same reason as onIngestProgress/onIngestDone/
    // onIngestError above — FormattingNoteDialog subscribes to this on
    // mount whenever it renders open, and the real EventsOn binding
    // throws outside a live Wails runtime.
    onFormattingProgress: vi.fn(() => vi.fn()),
  }
})

// Add is a type selector (spec 2.21): the Markdown flow starts from its
// "Markdown" menu item, the link flow from "Link".
async function addMarkdownFrom(user: ReturnType<typeof userEvent.setup>, buttonName: string) {
  await user.click(screen.getByRole('button', { name: buttonName }))
  await user.click(await screen.findByRole('menuitem', { name: 'Markdown' }))
}

function defaultPreview(overrides: Partial<ImportPreview> = {}): ImportPreview {
  return {
    displayPath: 'go.md',
    sourceUrl: '',
    originalContent: 'raw go notes',
    formattedContent: '# Go\n\nFormatted go notes.',
    formattingFailed: false,
    failedSections: [],
    structureWarnings: [],
    stats: { headingsBefore: 0, headingsAfter: 1, paragraphsBefore: 1, paragraphsAfter: 1 },
    chunks: [{ heading: 'Go', content: 'Formatted go notes.', charCount: 19, estimatedTokens: 4 }],
    skipped: false,
    skippedReason: '',
    ...overrides,
  }
}

// Mocks a non-skipped preview resolving successfully — the default for
// every test that needs to reach the Review dialog.
function setupPreviewSuccess(overrides: Partial<ImportPreview> = {}) {
  vi.mocked(previewImport).mockResolvedValueOnce(defaultPreview(overrides))
}

// IngestProgressDialog (rendered for real, not mocked) only reaches its
// "finished" state via onIngestDone/onIngestError — confirmImport's own
// resolution just guards an unhandled rejection. Mirrors
// ingest-progress-dialog.test.tsx's own setupSubscriptions helper.
function setupIngestDialogSubscriptions() {
  let doneHandler: (summary: IngestSummary) => void = () => {}
  vi.mocked(onIngestProgress).mockReturnValue(vi.fn())
  vi.mocked(onIngestDone).mockImplementation((handler) => {
    doneHandler = handler
    return vi.fn()
  })
  vi.mocked(onIngestError).mockReturnValue(vi.fn())
  vi.mocked(confirmImport).mockReturnValue(new Promise(() => {}))
  return {
    emitDone: (summary: IngestSummary) => act(() => doneHandler(summary)),
  }
}

// Once finished, the dialog's footer "Close" button and its built-in X icon
// control both carry the accessible name "Close" — see
// ingest-progress-dialog.test.tsx's own findFooterCloseButton, mirrored
// here since IngestProgressDialog is rendered for real, not mocked.
function findFooterCloseButton() {
  return screen.findAllByRole('button', { name: 'Close' }).then((buttons) => buttons[0])
}

const EMPTY_SUMMARY: IngestSummary = {
  filesScanned: 1,
  filesIngested: 1,
  filesSkipped: 0,
  filesFailed: 0,
  chunksCreated: 3,
  failures: [],
  indexWarnings: [],
}

const DISTRIBUTED_SYSTEMS = {
  itemId: 'item-1',
  title: 'Distributed Systems',
  path: 'notes/ds.md',
  chunkCount: 12,
  ingestedAt: '2024-01-01T00:00:00Z',
}

const CAP_THEOREM = {
  itemId: 'item-2',
  title: 'CAP theorem',
  path: 'cap.md',
  chunkCount: 1,
  ingestedAt: '2024-01-02T00:00:00Z',
}

type PanelProps = Partial<ComponentProps<typeof StudySourcesPanel>> & { sessionId: string }

// Every test that is not about opening a mind map, quiz or lab gets inert
// handlers, so each render only names what it is about.
function Panel(props: PanelProps) {
  return (
    <StudySourcesPanel
      onOpenMindMap={vi.fn()}
      onStartQuiz={vi.fn()}
      onStartExam={vi.fn()}
      {...props}
    />
  )
}

describe('StudySourcesPanel', () => {
  it('shows a loading state before the sources arrive', () => {
    // Given a load that never resolves during this test
    vi.mocked(listSessionSources).mockImplementationOnce(() => new Promise(() => {}))

    // When the panel mounts
    render(<Panel sessionId="session-1" />)

    // Then a loading message shows, not the empty state
    expect(screen.getByText('Loading sources…')).toBeInTheDocument()
    expect(screen.queryByText('No sources imported yet.')).not.toBeInTheDocument()
  })

  it('shows an empty state when the session has no imported documents', async () => {
    // Given a session with nothing imported
    vi.mocked(listSessionSources).mockResolvedValueOnce([])

    // When the panel loads
    render(<Panel sessionId="session-1" />)

    // Then the empty state shows, with its own explanation and Add action
    expect(await screen.findByText('No sources imported yet.')).toBeInTheDocument()
    expect(
      screen.getByText('The chat searches these documents when answering.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add a source' })).toBeInTheDocument()
  })

  it('shows every imported document, oldest first, with its path and chunk count', async () => {
    // Given a session with two imported documents
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS, CAP_THEOREM])

    // When the panel loads
    render(<Panel sessionId="session-1" />)

    // Then both render with their title, path and chunk count, singular for one chunk
    expect(await screen.findByText('Distributed Systems')).toBeInTheDocument()
    expect(screen.getByText('notes/ds.md · 12 chunks')).toBeInTheDocument()
    expect(screen.getByText('CAP theorem')).toBeInTheDocument()
    expect(screen.getByText('cap.md · 1 chunk')).toBeInTheDocument()
  })

  it('shows the header count for every loaded document', async () => {
    // Given two imported documents
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS, CAP_THEOREM])

    // When the panel loads
    render(<Panel sessionId="session-1" />)

    // Then the Sources section header shows the total count
    expect(await screen.findByRole('button', { name: /Sources\s*2/ })).toBeInTheDocument()
  })

  it('shows an error with a retry action when loading fails', async () => {
    // Given a load that fails
    vi.mocked(listSessionSources).mockRejectedValueOnce(new Error('database unavailable'))

    // When the panel loads
    render(<Panel sessionId="session-1" />)

    // Then the error shows with a Retry action, instead of the list/empty state
    expect(await screen.findByText('database unavailable')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })

  it('retrying reloads the sources', async () => {
    // Given a load that failed once
    vi.mocked(listSessionSources).mockRejectedValueOnce(new Error('database unavailable'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByRole('button', { name: 'Retry' })

    // When retrying, and the second attempt succeeds
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    // Then the list shows
    expect(await screen.findByText('Distributed Systems')).toBeInTheDocument()
  })

  it('reloads when sessionId changes', async () => {
    // Given session-1's document loaded
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const { rerender } = render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')

    // When the panel is handed a different session
    vi.mocked(listSessionSources).mockResolvedValueOnce([CAP_THEOREM])
    rerender(<Panel sessionId="session-2" />)

    // Then it loads and shows that session's documents instead
    expect(await screen.findByText('CAP theorem')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByText('Distributed Systems')).not.toBeInTheDocument())
    expect(listSessionSources).toHaveBeenCalledWith('session-2')
  })

  it('opens a confirmation naming the document when Remove is picked from its menu', async () => {
    // Given one document loaded
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')

    // When opening its ⋮ menu and picking Remove
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))

    // Then a confirmation names the document and explains the scope
    const dialog = await screen.findByRole('alertdialog')
    expect(within(dialog).getByText('Remove Distributed Systems?')).toBeInTheDocument()
    expect(
      within(dialog).getByText(
        'It will no longer be searched in this session. The file on your computer is not changed.',
      ),
    ).toBeInTheDocument()
    expect(dialog.querySelector('p.text-destructive')).toBeNull()
  })

  it('cancelling the confirmation removes nothing', async () => {
    // Given the confirmation open for one document
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))
    const dialog = await screen.findByRole('alertdialog')

    // When cancelling
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))

    // Then nothing was removed, and the confirmation closes
    expect(removeSessionSource).not.toHaveBeenCalled()
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })

  it('confirming Remove deletes the document and reloads the list', async () => {
    // Given the confirmation open for one document, and a removal that succeeds
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(removeSessionSource).mockResolvedValueOnce()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))
    const dialog = await screen.findByRole('alertdialog')

    // When confirming
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))

    // Then it removed the right document, reloaded, and the confirmation closed
    expect(removeSessionSource).toHaveBeenCalledWith('session-1', 'item-1')
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    expect(await screen.findByText('No sources imported yet.')).toBeInTheDocument()
    expect(listSessionSources).toHaveBeenCalledTimes(2)
  })

  it('a failed removal keeps the confirmation open and shows the error inside it', async () => {
    // Given the confirmation open for one document, and a removal that fails
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(removeSessionSource).mockRejectedValueOnce(new Error('ingest: source not found'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))
    const dialog = await screen.findByRole('alertdialog')

    // When confirming and it fails
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))

    // Then the confirmation stays open, showing the error, and the row survives
    expect(await within(dialog).findByText('ingest: source not found')).toBeInTheDocument()
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()
    expect(screen.getByText('Distributed Systems')).toBeInTheDocument()
    expect(listSessionSources).toHaveBeenCalledOnce()
  })

  it('reopening the confirmation for another document clears a previous error', async () => {
    // Given a failed removal attempt on one document
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS, CAP_THEOREM])
    vi.mocked(removeSessionSource).mockRejectedValueOnce(new Error('ingest: source not found'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))
    await within(dialog).findByText('ingest: source not found')
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

    // When opening the confirmation for a different document
    await user.click(screen.getByRole('button', { name: 'CAP theorem options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))

    // Then the stale error from the other document is gone
    expect(screen.queryByText('ingest: source not found')).not.toBeInTheDocument()
  })

  it('disables Cancel/Remove and ignores Escape while a removal is in flight', async () => {
    // Given a removal held pending until released
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    let resolveRemove: () => void = () => {}
    vi.mocked(removeSessionSource).mockReturnValueOnce(
      new Promise((resolve) => {
        resolveRemove = resolve
      }),
    )
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))
    const dialog = await screen.findByRole('alertdialog')

    // When confirming, while the removal is still pending
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))

    // Then both actions are disabled, and Escape does not close it
    expect(within(dialog).getByRole('button', { name: 'Cancel' })).toBeDisabled()
    expect(within(dialog).getByRole('button', { name: 'Remove' })).toBeDisabled()
    await user.keyboard('{Escape}')
    expect(screen.getByRole('alertdialog')).toBeInTheDocument()

    // Cleanup: release the pending removal (whose success reloads the list)
    // so it doesn't leak into another test
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    resolveRemove()
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })

  it('retrying Remove in the same confirmation clears the previous error on success', async () => {
    // Given a first Remove attempt that failed
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(removeSessionSource).mockRejectedValueOnce(new Error('ingest: source not found'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByRole('button', { name: 'Distributed Systems options' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Remove' }))
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))
    await within(dialog).findByText('ingest: source not found')

    // When retrying, in the same still-open confirmation, held pending
    let resolveRetry: () => void = () => {}
    vi.mocked(removeSessionSource).mockReturnValueOnce(
      new Promise((resolve) => {
        resolveRetry = resolve
      }),
    )
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))

    // Then no error shows at all, immediately, before the retry even
    // resolves — not just the old text swapped for something else, and not
    // just once the dialog eventually closes
    expect(dialog.querySelector('p.text-destructive')).toBeNull()

    // And once it succeeds, the confirmation closes
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    resolveRetry()
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })

  it("disables each row's ⋮ menu, with a reason, while the index is retrying", async () => {
    // Given the index is retrying
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" mutationsDisabled />)
    await screen.findByText('Distributed Systems')

    // Then the row's menu trigger is disabled, with the reason as a tooltip
    const optionsButton = screen.getByRole('button', { name: 'Distributed Systems options' })
    expect(optionsButton).toBeDisabled()
    await user.hover(optionsButton)
    expect(await screen.findByText('Rebuilding knowledge index…')).toBeInTheDocument()
  })

  it('Add opens the file picker, then the Review dialog once the preview resolves', async () => {
    // Given a picker that resolves to a chosen file, and a preview that
    // formats and chunks it without persisting anything
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Add
    await addMarkdownFrom(user, 'Add source')

    // Then the Review dialog opens for that session and path — not the
    // import dialog, which no file reaches without being approved first
    expect(await screen.findByText('Review import')).toBeInTheDocument()
    expect(previewImport).toHaveBeenCalledWith('session-1', '/home/user/notes/go.md')
    expect(screen.queryByText('Importing notes')).not.toBeInTheDocument()
  })

  it('approving the review opens the import dialog, confirming exactly the approved content', async () => {
    // Given a reviewed preview the user is about to approve
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess({ formattedContent: '# Go\n\nApproved during review.' })
    setupIngestDialogSubscriptions()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Review import')

    // When approving it
    await user.click(screen.getByRole('button', { name: 'Approve & import' }))

    // Then the import dialog opens and confirms exactly the approved text
    // — never a re-read of the file
    expect(await screen.findByText('Importing notes')).toBeInTheDocument()
    expect(confirmImport).toHaveBeenCalledWith(
      'session-1',
      '/home/user/notes/go.md',
      '# Go\n\nApproved during review.',
    )
  })

  it('cancelling the review discards the preview without importing anything', async () => {
    // Given an open Review dialog
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Review import')

    // When cancelling it
    await user.click(screen.getByRole('button', { name: 'Cancel' }))

    // Then it is simply dismissed — nothing was persisted during preview,
    // so there is nothing to undo
    expect(screen.queryByText('Review import')).not.toBeInTheDocument()
    expect(screen.queryByText('Importing notes')).not.toBeInTheDocument()
    expect(confirmImport).not.toHaveBeenCalled()
  })

  it("a second, unrelated review starts fresh on the Formatted tab, not carrying over the previous review's tab selection", async () => {
    // Given a first review where the user switches to the Chunks tab,
    // then cancels
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Review import')
    await user.click(screen.getByRole('button', { name: 'Chunks (1)' }))
    expect(screen.getByText(/will be created from this document/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByText('Review import')).not.toBeInTheDocument())

    // When a second, unrelated file is reviewed
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/other.md')
    setupPreviewSuccess()
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Review import')

    // Then it opens on the default Formatted tab, not the Chunks tab left
    // selected by the previous, unrelated review
    expect(screen.queryByText(/will be created from this document/)).not.toBeInTheDocument()
    expect(screen.getByText('Original')).toBeInTheDocument()
  })

  it('a file unchanged since its last import reloads silently, without opening the Review dialog', async () => {
    // Given a picker that resolves to a file whose preview reports it as
    // unchanged since its last import
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess({ skipped: true, skippedReason: 'unchanged since last import', chunks: [] })
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Add
    await addMarkdownFrom(user, 'Add source')

    // Then the panel just reloads — the same silent skip ImportFile always
    // had — and no Review dialog ever opens
    expect(await screen.findByText('Distributed Systems')).toBeInTheDocument()
    expect(screen.queryByText('Review import')).not.toBeInTheDocument()
  })

  it('a failed preview shows the inline error copy', async () => {
    // Given a picker that resolves, but whose preview call fails
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    vi.mocked(previewImport).mockRejectedValueOnce(new Error('index is loading'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Add
    await addMarkdownFrom(user, 'Add source')

    // Then the existing inline error slot reports it, and no Review
    // dialog opens
    expect(
      await screen.findByText('Failed to prepare the import. Please try again.'),
    ).toBeInTheDocument()
    expect(screen.queryByText('Review import')).not.toBeInTheDocument()
  })

  it('shows a status message and disables Add while the preview is loading', async () => {
    // Given a picker that resolves, and a preview that never settles
    // during this test
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    vi.mocked(previewImport).mockImplementationOnce(() => new Promise(() => {}))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Add
    await addMarkdownFrom(user, 'Add source')

    // Then the FormattingNoteDialog opens (a real Radix modal, so the
    // background panel — Add included — is hidden from the accessibility
    // tree while it's up; `hidden: true` looks past that), and Add itself
    // stays disabled underneath it
    expect(await screen.findByText('Formatting note…')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add source', hidden: true })).toBeDisabled()
  })

  it('renders the header Add button with the default (primary) variant, unlike the outline empty-state one', async () => {
    // Given an empty session
    vi.mocked(listSessionSources).mockResolvedValueOnce([])

    // When the panel loads
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // Then the header's Add button is styled as primary, distinct from the
    // empty state's outline "Add a source" button
    expect(screen.getByRole('button', { name: 'Add source' })).toHaveAttribute(
      'data-variant',
      'default',
    )
    expect(screen.getByRole('button', { name: 'Add a source' })).toHaveAttribute(
      'data-variant',
      'outline',
    )
  })

  it('never shows the retrying tooltip while Add is enabled', async () => {
    // Given Add is enabled (mutationsDisabled defaults to false)
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')

    // When hovering it
    await user.hover(screen.getByRole('button', { name: 'Add source' }))

    // Then no "retrying" tooltip ever appears
    expect(screen.queryByText('Rebuilding knowledge index…')).not.toBeInTheDocument()
  })

  it('shows no picker error on mount', () => {
    // Given a fresh panel (the load itself never resolves in this test)
    vi.mocked(listSessionSources).mockImplementationOnce(() => new Promise(() => {}))

    // When it mounts
    const { container } = render(<Panel sessionId="session-1" />)

    // Then no destructive-styled message renders at all — not even an empty one
    expect(container.querySelector('.text-destructive')).toBeNull()
  })

  it('clears a previous picker error once Add succeeds', async () => {
    // Given a first Add attempt whose picker failed
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockRejectedValueOnce(new Error('dialog unavailable'))
    const user = userEvent.setup()
    const { container } = render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Failed to open the notes picker. Please try again.')

    // When clicking Add again and the picker succeeds this time
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess()
    await addMarkdownFrom(user, 'Add source')

    // Then the stale error is cleared — not just replaced by different text
    await screen.findByText('Review import')
    expect(container.querySelector('.text-destructive')).toBeNull()
  })

  it('a cancelled picker does nothing', async () => {
    // Given a picker the user cancelled (resolves to an empty path)
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('')
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Add
    await addMarkdownFrom(user, 'Add source')

    // Then no preview is even requested, and no dialog opens
    await waitFor(() => expect(pickNotesFile).toHaveBeenCalled())
    expect(previewImport).not.toHaveBeenCalled()
    expect(screen.queryByText('Review import')).not.toBeInTheDocument()
    expect(screen.queryByText('Importing notes')).not.toBeInTheDocument()
  })

  it('a rejected picker shows the inline error copy', async () => {
    // Given a picker that fails to open
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockRejectedValueOnce(new Error('dialog unavailable'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Add
    await addMarkdownFrom(user, 'Add source')

    // Then the existing inline error copy shows, and no dialog opens
    expect(
      await screen.findByText('Failed to open the notes picker. Please try again.'),
    ).toBeInTheDocument()
    expect(screen.queryByText('Review import')).not.toBeInTheDocument()
  })

  it('clicking Example downloads the example note', async () => {
    // Given a save dialog that succeeds
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(downloadExampleNote).mockResolvedValueOnce('/home/user/notes/example-note.md')
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Example
    await user.click(screen.getByRole('button', { name: 'Download example note' }))

    // Then the download was triggered
    await waitFor(() => expect(downloadExampleNote).toHaveBeenCalled())
  })

  it('a failed example-note download shows the inline error copy', async () => {
    // Given a save dialog that fails
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(downloadExampleNote).mockRejectedValueOnce(new Error('dialog unavailable'))
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking Example
    await user.click(screen.getByRole('button', { name: 'Download example note' }))

    // Then the inline error copy shows
    expect(
      await screen.findByText('Failed to save the example note. Please try again.'),
    ).toBeInTheDocument()
  })

  it('clears a previous example-note download error once Add succeeds', async () => {
    // Given a failed example-note download
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(downloadExampleNote).mockRejectedValueOnce(new Error('dialog unavailable'))
    const user = userEvent.setup()
    const { container } = render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await user.click(screen.getByRole('button', { name: 'Download example note' }))
    await screen.findByText('Failed to save the example note. Please try again.')

    // When Add succeeds afterwards
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess()
    await addMarkdownFrom(user, 'Add a source')

    // Then the stale error is cleared
    await screen.findByText('Review import')
    expect(container.querySelector('.text-destructive')).toBeNull()
  })

  it('closing the import dialog reloads the sources list', async () => {
    // Given a picker that resolves to a chosen file, a preview that's
    // approved, and an import that finishes
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess()
    const { emitDone } = setupIngestDialogSubscriptions()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Review import')
    await user.click(screen.getByRole('button', { name: 'Approve & import' }))
    await screen.findByText('Importing notes')
    emitDone(EMPTY_SUMMARY)

    // When closing the finished dialog
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    await user.click(await findFooterCloseButton())

    // Then the dialog itself closes, and the panel reloads and shows the
    // newly imported document
    expect(await screen.findByText('Distributed Systems')).toBeInTheDocument()
    expect(screen.queryByText('Importing notes')).not.toBeInTheDocument()
    expect(listSessionSources).toHaveBeenCalledTimes(2)
  })

  it('using the empty state\'s "Add a source" action also opens the picker', async () => {
    // Given an empty session
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(pickNotesFile).mockResolvedValueOnce('')
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When clicking the empty state's own Add action
    await addMarkdownFrom(user, 'Add a source')

    // Then it opens the same picker
    expect(pickNotesFile).toHaveBeenCalledOnce()
  })

  it('disables Add, with a reason, while the index is retrying', async () => {
    // Given the index is retrying
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" mutationsDisabled />)
    await screen.findByText('Distributed Systems')

    // Then Add is disabled, with the reason available as a tooltip
    const addButton = screen.getByRole('button', { name: 'Add source' })
    expect(addButton).toBeDisabled()
    await user.hover(addButton)
    expect(await screen.findByText('Rebuilding knowledge index…')).toBeInTheDocument()
  })

  it('opens the document viewer when a row is clicked', async () => {
    // Given a loaded source and its document
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(getSessionSourceDocument).mockResolvedValueOnce({
      itemId: 'item-1',
      title: 'Distributed Systems',
      path: 'notes/ds.md',
      segments: [{ text: 'The scheduler multiplexes M:N goroutines.', chunkId: 'chunk-1' }],
    })
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')

    // When clicking the row
    await user.click(screen.getByText('Distributed Systems'))

    // Then the viewer opens for that document, not a highlighted passage
    expect(getSessionSourceDocument).toHaveBeenCalledWith('session-1', 'item-1')
    await waitFor(() =>
      expect(
        screen.getByText('The scheduler multiplexes M:N goroutines.', { exact: false }),
      ).toBeInTheDocument(),
    )
    // And the list itself is no longer rendered
    expect(screen.queryByRole('heading', { name: 'Session materials' })).not.toBeInTheDocument()
  })

  it('returns to the list when the viewer\'s "Sources" back button is clicked', async () => {
    // Given the viewer open for a document
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(getSessionSourceDocument).mockResolvedValueOnce({
      itemId: 'item-1',
      title: 'Distributed Systems',
      path: 'notes/ds.md',
      segments: [{ text: 'Body text.', chunkId: 'chunk-1' }],
    })
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')
    await user.click(screen.getByText('Distributed Systems'))
    await waitFor(() => expect(screen.getByText('Body text.')).toBeInTheDocument())

    // When clicking the back button
    await user.click(screen.getByRole('button', { name: /sources/i }))

    // Then the list is shown again
    expect(screen.getByRole('heading', { name: 'Session materials' })).toBeInTheDocument()
    expect(screen.queryByText('Body text.')).not.toBeInTheDocument()
  })

  it('opens the viewer at the requested document and chunk when openRequest is set', async () => {
    // Given a panel showing the list
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(getSessionSourceDocument).mockResolvedValueOnce({
      itemId: 'item-1',
      title: 'Distributed Systems',
      path: 'notes/ds.md',
      segments: [{ text: 'The scheduler multiplexes M:N goroutines.', chunkId: 'chunk-1' }],
    })
    const { rerender } = render(<Panel sessionId="session-1" openRequest={null} />)
    await screen.findByText('Distributed Systems')

    // When an external open request arrives (a citation click in the chat)
    rerender(<Panel sessionId="session-1" openRequest={{ itemId: 'item-1', chunkId: 'chunk-1' }} />)

    // Then the viewer opens for that document, not the list
    await waitFor(() =>
      expect(
        screen.getByText('The scheduler multiplexes M:N goroutines.', { exact: false }),
      ).toBeInTheDocument(),
    )
    expect(screen.queryByRole('heading', { name: 'Session materials' })).not.toBeInTheDocument()
  })

  it('re-scrolls to the same passage when the exact same citation is requested again', async () => {
    // Given the viewer already open at chunk-1, from one citation click
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(getSessionSourceDocument).mockResolvedValueOnce({
      itemId: 'item-1',
      title: 'Distributed Systems',
      path: 'notes/ds.md',
      segments: [{ text: 'The scheduler multiplexes M:N goroutines.', chunkId: 'chunk-1' }],
    })
    const scrollIntoView = vi
      .spyOn(Element.prototype, 'scrollIntoView')
      .mockImplementation(() => {})
    const { rerender } = render(<Panel sessionId="session-1" openRequest={null} />)
    await screen.findByText('Distributed Systems')
    rerender(<Panel sessionId="session-1" openRequest={{ itemId: 'item-1', chunkId: 'chunk-1' }} />)
    await waitFor(() =>
      expect(
        screen.getByText('The scheduler multiplexes M:N goroutines.', { exact: false }),
      ).toBeInTheDocument(),
    )
    // The scroll runs in an effect after the commit, which can land after the
    // text shows up on a loaded machine, so it is waited for too
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalledTimes(1))

    // When the exact same citation is clicked again — a fresh request object
    // with the identical itemId/chunkId (the document is already loaded, so
    // it never refetches)
    rerender(<Panel sessionId="session-1" openRequest={{ itemId: 'item-1', chunkId: 'chunk-1' }} />)

    // Then it scrolls to the passage again, instead of silently doing
    // nothing because sessionId/itemId/chunkId all stayed the same
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalledTimes(2))
  })

  it('does not throw when openRequest transitions back to null after being set', async () => {
    // Given the viewer open from an earlier citation request
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    vi.mocked(getSessionSourceDocument).mockResolvedValueOnce({
      itemId: 'item-1',
      title: 'Distributed Systems',
      path: 'notes/ds.md',
      segments: [{ text: 'The scheduler multiplexes M:N goroutines.', chunkId: 'chunk-1' }],
    })
    const { rerender } = render(<Panel sessionId="session-1" openRequest={null} />)
    await screen.findByText('Distributed Systems')
    rerender(<Panel sessionId="session-1" openRequest={{ itemId: 'item-1' }} />)
    await waitFor(() =>
      expect(
        screen.getByText('The scheduler multiplexes M:N goroutines.', { exact: false }),
      ).toBeInTheDocument(),
    )

    // When openRequest is cleared back to null (e.g. AppShell clearing it on
    // a session change)
    expect(() => rerender(<Panel sessionId="session-1" openRequest={null} />)).not.toThrow()
  })

  it('does nothing when openRequest is null', async () => {
    // Given a panel showing the list
    vi.mocked(listSessionSources).mockResolvedValueOnce([DISTRIBUTED_SYSTEMS])
    render(<Panel sessionId="session-1" openRequest={null} />)

    // Then the list stays shown, not the viewer
    await screen.findByText('Distributed Systems')
    expect(screen.getByRole('heading', { name: 'Session materials' })).toBeInTheDocument()
  })
})

describe('StudySourcesPanel — Add → Link (spec 2.21)', () => {
  const LINK_URL = 'https://example.com/article'

  async function openLinkDialog(user: ReturnType<typeof userEvent.setup>) {
    await user.click(screen.getByRole('button', { name: 'Add source' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Link' }))
  }

  async function submitLink(user: ReturnType<typeof userEvent.setup>, url = LINK_URL) {
    await user.type(await screen.findByLabelText('Link URL'), url)
    await user.click(screen.getByRole('button', { name: 'Continue' }))
  }

  function linkPreview(overrides: Partial<ImportPreview> = {}): ImportPreview {
    return defaultPreview({
      displayPath: 'Go Article',
      sourceUrl: LINK_URL,
      formattedContent: '# Go\n\nApproved link text.',
      ...overrides,
    })
  }

  it('offers Markdown and Link from the Add button', async () => {
    // Given an empty panel
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When opening the Add menu
    await user.click(screen.getByRole('button', { name: 'Add source' }))

    // Then both source types are offered
    expect(await screen.findByRole('menuitem', { name: 'Markdown' })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: 'Link' })).toBeInTheDocument()
  })

  it('Link opens the URL dialog without touching the file picker', async () => {
    // Given an empty panel
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When choosing Link
    await openLinkDialog(user)

    // Then the URL dialog is shown and no file picker was opened
    expect(await screen.findByLabelText('Link URL')).toBeInTheDocument()
    expect(pickNotesFile).not.toHaveBeenCalled()
  })

  it('submitting a URL previews it, then opens the Review dialog', async () => {
    // Given a link whose preview resolves
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(previewLinkImport).mockResolvedValueOnce(linkPreview())
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When submitting the URL
    await openLinkDialog(user)
    await submitLink(user)

    // Then the Review dialog opens for the previewed page, nothing persisted yet
    expect(await screen.findByText('Review import')).toBeInTheDocument()
    expect(previewLinkImport).toHaveBeenCalledWith('session-1', LINK_URL)
    expect(confirmLinkImport).not.toHaveBeenCalled()
  })

  it('approving the review confirms the link import with the echoed URL and exact content', async () => {
    // Given a reviewed link preview about to be approved
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(previewLinkImport).mockResolvedValueOnce(linkPreview())
    vi.mocked(confirmLinkImport).mockReturnValue(new Promise(() => {}))
    setupIngestDialogSubscriptions()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await openLinkDialog(user)
    await submitLink(user)
    await screen.findByText('Review import')

    // When approving it
    await user.click(screen.getByRole('button', { name: /import/i }))

    // Then the link — not a file — is confirmed, with exactly the reviewed text
    await waitFor(() =>
      expect(confirmLinkImport).toHaveBeenCalledWith(
        'session-1',
        LINK_URL,
        '# Go\n\nApproved link text.',
      ),
    )
    expect(confirmImport).not.toHaveBeenCalled()
  })

  it('shows friendly copy when the link cannot be read', async () => {
    // Given a link the backend refuses as a private address
    vi.mocked(listSessionSources).mockResolvedValueOnce([])
    vi.mocked(previewLinkImport).mockRejectedValueOnce(
      'ingest: fetching x: web: host is not allowed',
    )
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')

    // When submitting it
    await openLinkDialog(user)
    await submitLink(user, 'http://192.168.0.1/admin')

    // Then the actionable reason is shown and no Review dialog opens
    expect(await screen.findByText(/private or local network/)).toBeInTheDocument()
    expect(screen.queryByText('Review import')).not.toBeInTheDocument()
  })

  it('cancelling the Review dialog clears the link so a later file import is not mistaken for it', async () => {
    // Given a link preview that is then cancelled in Review
    vi.mocked(listSessionSources).mockResolvedValue([])
    vi.mocked(previewLinkImport).mockResolvedValueOnce(linkPreview())
    vi.mocked(pickNotesFile).mockResolvedValueOnce('/home/user/notes/go.md')
    setupPreviewSuccess({ formattedContent: '# File\n\nApproved file text.' })
    vi.mocked(confirmLinkImport).mockClear()
    setupIngestDialogSubscriptions()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('No sources imported yet.')
    await openLinkDialog(user)
    await submitLink(user)
    await screen.findByText('Review import')
    await user.click(screen.getByRole('button', { name: /cancel/i }))

    // When importing a Markdown file afterwards and approving it
    await addMarkdownFrom(user, 'Add source')
    await screen.findByText('Review import')
    await user.click(screen.getByRole('button', { name: /import/i }))

    // Then the file path is confirmed, never the earlier link
    await waitFor(() =>
      expect(confirmImport).toHaveBeenCalledWith(
        'session-1',
        '/home/user/notes/go.md',
        '# File\n\nApproved file text.',
      ),
    )
    expect(confirmLinkImport).not.toHaveBeenCalled()
  })
})

describe('StudySourcesPanel — Session materials (spec 4.5)', () => {
  const MIND_MAP = {
    id: 'mm-1',
    sessionId: 'session-1',
    sessionTitle: 'Caching',
    title: 'Eviction overview',
    createdAt: '2026-03-03T10:00:00Z',
    updatedAt: '2026-03-05T10:00:00Z',
    messageId: '',
  }
  const QUIZ = {
    id: 'quiz-1',
    sessionId: 'session-1',
    sessionTitle: 'Caching',
    difficulty: 'MEDIUM',
    questionCount: 10,
    createdAt: '2026-03-03T10:00:00Z',
    attemptCount: 0,
    latestScore: null,
    messageId: '',
  }
  const LAB = {
    sessionExerciseId: 'se-1',
    messageId: 'msg-1',
    challengeId: 'ch-1',
    kind: 'EXAM',
    title: 'Design a distributed LRU cache',
    difficulty: 'INTERMEDIATE',
    timeLimitMinutes: 45,
    status: 'NOT_STARTED',
    attempts: 0,
    latest: null,
  }

  function loadAll() {
    vi.mocked(listSessionSources).mockResolvedValue([DISTRIBUTED_SYSTEMS])
    vi.mocked(listSessionMindMaps).mockResolvedValue([MIND_MAP])
    vi.mocked(listSessionQuizzes).mockResolvedValue([QUIZ])
    vi.mocked(listSessionExercises).mockResolvedValue([LAB])
  }

  it('titles the panel Session materials and lists the four sections in order', async () => {
    loadAll()
    render(<Panel sessionId="session-1" />)

    expect(screen.getByRole('heading', { name: 'Session materials' })).toBeInTheDocument()
    const headers = screen.getAllByRole('button', {
      name: /^(Sources|Mind maps|Arch Labs|Quizzes)/,
    })
    expect(headers.map((header) => header.textContent?.replace(/\d+$/, ''))).toEqual([
      'Sources',
      'Mind maps',
      'Arch Labs',
      'Quizzes',
    ])
  })

  it('opens only Sources by default', async () => {
    loadAll()
    render(<Panel sessionId="session-1" />)

    expect(await screen.findByText('Distributed Systems')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Sources/ })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    for (const name of [/^Mind maps/, /^Arch Labs/, /^Quizzes/]) {
      expect(screen.getByRole('button', { name })).toHaveAttribute('aria-expanded', 'false')
    }
    expect(screen.queryByText('Eviction overview')).not.toBeInTheDocument()
  })

  it('shows each count in its header even while the section is closed', async () => {
    loadAll()
    render(<Panel sessionId="session-1" />)

    expect(await screen.findByRole('button', { name: /^Mind maps\s*1$/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Arch Labs\s*1$/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Quizzes\s*1$/ })).toBeInTheDocument()
  })

  it('opens and closes a section from its header, independent of the others', async () => {
    loadAll()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await screen.findByText('Distributed Systems')

    await user.click(screen.getByRole('button', { name: /^Mind maps/ }))
    expect(await screen.findByText('Eviction overview')).toBeInTheDocument()
    expect(screen.getByText('Distributed Systems')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /^Sources/ }))
    expect(screen.queryByText('Distributed Systems')).not.toBeInTheDocument()
    expect(screen.getByText('Eviction overview')).toBeInTheDocument()
  })

  it('goes back to only Sources open when the session changes', async () => {
    loadAll()
    const user = userEvent.setup()
    const { rerender } = render(<Panel sessionId="session-1" />)
    await user.click(screen.getByRole('button', { name: /^Quizzes/ }))
    await user.click(screen.getByRole('button', { name: /^Sources/ }))

    rerender(<Panel sessionId="session-2" />)

    expect(screen.getByRole('button', { name: /^Sources/ })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    expect(screen.getByRole('button', { name: /^Quizzes/ })).toHaveAttribute(
      'aria-expanded',
      'false',
    )
  })

  it('opens a mind map in the session when its row is clicked', async () => {
    loadAll()
    const onOpenMindMap = vi.fn()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" onOpenMindMap={onOpenMindMap} />)

    await user.click(screen.getByRole('button', { name: /^Mind maps/ }))
    await user.click(await screen.findByRole('button', { name: /Eviction overview/ }))

    expect(onOpenMindMap).toHaveBeenCalledWith('mm-1', 'session-1')
  })

  it('starts a quiz in the session when its row is clicked', async () => {
    loadAll()
    const onStartQuiz = vi.fn()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" onStartQuiz={onStartQuiz} />)

    await user.click(screen.getByRole('button', { name: /^Quizzes/ }))
    await user.click(await screen.findByRole('button', { name: /Quiz 1/ }))

    expect(onStartQuiz).toHaveBeenCalledWith('quiz-1', 'session-1')
  })

  it('shows the exam rules for an Arch Lab and starts it only after confirming', async () => {
    loadAll()
    const onStartExam = vi.fn()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" onStartExam={onStartExam} />)

    await user.click(screen.getByRole('button', { name: /^Arch Labs/ }))
    await user.click(await screen.findByRole('button', { name: /Design a distributed LRU cache/ }))
    expect(onStartExam).not.toHaveBeenCalled()

    await user.click(await screen.findByRole('button', { name: 'Start exam' }))

    expect(onStartExam).toHaveBeenCalledWith(
      {
        id: 'ch-1',
        title: 'Design a distributed LRU cache',
        difficulty: 'INTERMEDIATE',
        timeLimitMinutes: 45,
      },
      'session-1',
    )
  })

  it('cancelling the exam rules starts nothing', async () => {
    loadAll()
    const onStartExam = vi.fn()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" onStartExam={onStartExam} />)
    await user.click(screen.getByRole('button', { name: /^Arch Labs/ }))
    await user.click(await screen.findByRole('button', { name: /Design a distributed LRU cache/ }))

    await user.click(await screen.findByRole('button', { name: 'Cancel' }))

    expect(onStartExam).not.toHaveBeenCalled()
  })

  it('reloads the mind maps, quizzes and labs when the materials revision changes', async () => {
    loadAll()
    const { rerender } = render(<Panel sessionId="session-1" materialsRevision={0} />)
    await waitFor(() => expect(listSessionQuizzes).toHaveBeenCalledTimes(1))

    rerender(<Panel sessionId="session-1" materialsRevision={1} />)

    await waitFor(() => expect(listSessionQuizzes).toHaveBeenCalledTimes(2))
  })

  it('offers no way to add or remove anything but sources, and no search field', async () => {
    loadAll()
    const user = userEvent.setup()
    render(<Panel sessionId="session-1" />)
    await user.click(screen.getByRole('button', { name: /^Mind maps/ }))
    await user.click(screen.getByRole('button', { name: /^Quizzes/ }))
    await screen.findByText('Eviction overview')

    expect(screen.getAllByRole('button', { name: /^Add/ })).toHaveLength(1)
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })
})
