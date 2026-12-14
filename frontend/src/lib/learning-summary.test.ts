import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  CancelLearningSummaryGeneration,
  GenerateLearningSummary,
  GetLearningSummary,
} from '../../wailsjs/go/desktop/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { setLabLanguage } from '@/i18n'
import {
  cancelLearningSummaryGeneration,
  formatLearningSummaryDate,
  generateLearningSummary,
  getLearningSummary,
  learningSummaryErrorCode,
  learningSummaryErrorMessage,
  onLearningSummaryFinished,
} from './learning-summary'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  CancelLearningSummaryGeneration: vi.fn(),
  GenerateLearningSummary: vi.fn(),
  GetLearningSummary: vi.fn(),
}))

vi.mock('../../wailsjs/runtime/runtime', () => ({
  EventsOn: vi.fn(),
}))

const summary = {
  content: '## Concepts learned\n- LRU',
  model: 'anthropic/x',
  language: 'en',
  createdAt: '2026-12-13T09:30:00Z',
}

describe('learning summary bindings', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads the state, turning a missing summary into null', async () => {
    vi.mocked(GetLearningSummary).mockResolvedValueOnce({
      summary: undefined,
      stale: false,
      generating: true,
    } as never)

    expect(await getLearningSummary('session-1')).toEqual({
      summary: null,
      stale: false,
      generating: true,
    })
    expect(GetLearningSummary).toHaveBeenCalledWith('session-1')
  })

  it('generates a summary and cancels a generation', async () => {
    vi.mocked(GenerateLearningSummary).mockResolvedValueOnce({
      summary,
      stale: false,
      generating: false,
    } as never)
    vi.mocked(CancelLearningSummaryGeneration).mockResolvedValueOnce()

    expect(await generateLearningSummary('session-1')).toEqual({
      summary,
      stale: false,
      generating: false,
    })
    expect(GenerateLearningSummary).toHaveBeenCalledWith('session-1')
    await cancelLearningSummaryGeneration()
    expect(CancelLearningSummaryGeneration).toHaveBeenCalledOnce()
  })

  it('listens to the end of a generation', () => {
    const unsubscribe = vi.fn()
    vi.mocked(EventsOn).mockReturnValueOnce(unsubscribe)
    const handler = vi.fn()

    const off = onLearningSummaryFinished(handler)
    const listener = vi.mocked(EventsOn).mock.calls[0][1]
    listener({ sessionId: 'session-1' })

    expect(vi.mocked(EventsOn).mock.calls[0][0]).toBe('learning-summary:finished')
    expect(handler).toHaveBeenCalledWith({ sessionId: 'session-1' })
    expect(off).toBe(unsubscribe)
  })
})

describe('learningSummaryErrorCode', () => {
  it('reads the code of a coded error, as an Error or a string', () => {
    const raw = '{"code":"nothing_to_summarize","message":"x"}'
    expect(learningSummaryErrorCode(new Error(raw))).toBe('nothing_to_summarize')
    expect(learningSummaryErrorCode(raw)).toBe('nothing_to_summarize')
  })

  it('is empty for anything else', () => {
    expect(learningSummaryErrorCode(new Error('boom'))).toBe('')
    expect(learningSummaryErrorCode('{"code":3}')).toBe('')
    expect(learningSummaryErrorCode('{"message":"x"}')).toBe('')
    expect(learningSummaryErrorCode('null')).toBe('')
    expect(learningSummaryErrorCode(42)).toBe('')
    expect(learningSummaryErrorCode('5')).toBe('')
    // Only an Error or a string is read: an array would stringify to the JSON.
    expect(learningSummaryErrorCode(['{"code":"cancelled"}'])).toBe('')
  })
})

describe('learningSummaryErrorMessage', () => {
  it.each([
    ['nothing_to_summarize', 'There is nothing to summarize yet. Talk to the tutor first.'],
    ['invalid_generation', 'The generated summary was not valid. Try again.'],
    ['generation_in_progress', 'A learning summary is already being generated.'],
    ['session_not_found', 'This study session no longer exists.'],
    ['cancelled', 'The generation was cancelled.'],
    ['timeout', 'The request took too long. Try again.'],
  ])('has its own message for %s', (code, message) => {
    setLabLanguage('en')
    expect(learningSummaryErrorMessage(`{"code":"${code}","message":"x"}`)).toBe(message)
  })

  it('has a message per known code and a generic one otherwise', () => {
    setLabLanguage('en')
    expect(learningSummaryErrorMessage('{"code":"cancelled","message":"x"}')).toBe(
      'The generation was cancelled.',
    )
    expect(learningSummaryErrorMessage('{"code":"internal","message":"x"}')).toBe(
      'Could not generate the learning summary. Try again.',
    )
    expect(learningSummaryErrorMessage(new Error('boom'))).toBe(
      'Could not generate the learning summary. Try again.',
    )
    setLabLanguage('pt')
    expect(learningSummaryErrorMessage('{"code":"timeout","message":"x"}')).toBe(
      'A solicitação demorou demais. Tente novamente.',
    )
    setLabLanguage('en')
  })
})

describe('formatLearningSummaryDate', () => {
  it('follows the assistant language', () => {
    setLabLanguage('en')
    const english = formatLearningSummaryDate('2026-12-13T09:30:00Z')
    setLabLanguage('pt')
    const portuguese = formatLearningSummaryDate('2026-12-13T09:30:00Z')
    setLabLanguage('en')

    expect(english).toMatch(/Dec 13, 2026/)
    expect(portuguese).toMatch(/13 de dez\.? de 2026/)
  })
})
