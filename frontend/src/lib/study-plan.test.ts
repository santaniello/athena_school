import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  AddStudyPlanMaterial,
  AddStudyPlanSubtopic,
  CreateStudyPlan,
  CreateStudyPlanTopic,
  DeleteStudyPlan,
  DeleteStudyPlanMaterial,
  DeleteStudyPlanSubtopic,
  DeleteStudyPlanTopic,
  GetStudyPlan,
  MoveStudyPlanSubtopic,
  RenameStudyPlanSubtopic,
  StartStudyPlanSubtopic,
  StopStudyPlanSubtopic,
  ToggleStudyPlanSubtopic,
  UpdateStudyPlanMaterial,
  UpdateStudyPlanTopic,
} from '../../wailsjs/go/desktop/App'
import { BrowserOpenURL } from '../../wailsjs/runtime/runtime'
import { setLabLanguage } from '@/i18n'
import {
  addStudyPlanMaterial,
  addStudyPlanSubtopic,
  createStudyPlan,
  createStudyPlanTopic,
  deleteStudyPlan,
  deleteStudyPlanMaterial,
  deleteStudyPlanSubtopic,
  deleteStudyPlanTopic,
  getStudyPlan,
  moveStudyPlanSubtopic,
  openStudyPlanLink,
  renameStudyPlanSubtopic,
  startStudyPlanSubtopic,
  stopStudyPlanSubtopic,
  studyPlanErrorMessage,
  toggleStudyPlanSubtopic,
  updateStudyPlanMaterial,
  updateStudyPlanTopic,
} from './study-plan'

vi.mock('../../wailsjs/go/desktop/App', () => ({
  GetStudyPlan: vi.fn(),
  CreateStudyPlan: vi.fn(),
  DeleteStudyPlan: vi.fn(),
  CreateStudyPlanTopic: vi.fn(),
  UpdateStudyPlanTopic: vi.fn(),
  DeleteStudyPlanTopic: vi.fn(),
  AddStudyPlanSubtopic: vi.fn(),
  RenameStudyPlanSubtopic: vi.fn(),
  DeleteStudyPlanSubtopic: vi.fn(),
  MoveStudyPlanSubtopic: vi.fn(),
  StartStudyPlanSubtopic: vi.fn(),
  StopStudyPlanSubtopic: vi.fn(),
  ToggleStudyPlanSubtopic: vi.fn(),
  AddStudyPlanMaterial: vi.fn(),
  UpdateStudyPlanMaterial: vi.fn(),
  DeleteStudyPlanMaterial: vi.fn(),
}))

vi.mock('../../wailsjs/runtime/runtime', () => ({ BrowserOpenURL: vi.fn() }))

describe('study plan bindings', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setLabLanguage('en')
  })

  it('reads a year with its topics as the backend derived them', async () => {
    vi.mocked(GetStudyPlan).mockResolvedValue({
      found: true,
      id: 'p1',
      year: 2026,
      topics: [
        {
          id: 't1',
          title: 'Kubernetes',
          startMonth: 2,
          endMonth: 4,
          status: 'IN_PROGRESS',
          overdue: true,
          done: 1,
          total: 2,
          subtopics: [
            { id: 's1', title: 'Pods', status: 'DONE' },
            { id: 's2', title: 'Helm', status: 'IN_PROGRESS' },
          ],
          materials: [{ id: 'm1', kind: 'BOOK', title: 'DDIA', url: '' }],
          currentSubtopic: { id: 's2', title: 'Helm' },
        },
        {
          id: 't2',
          title: 'Go',
          startMonth: 8,
          endMonth: 9,
          status: 'NOT_STARTED',
          overdue: false,
          done: 0,
          total: 0,
          subtopics: [],
          materials: [],
          currentSubtopic: null,
        },
      ],
    } as never)

    const plan = await getStudyPlan(2026)

    expect(GetStudyPlan).toHaveBeenCalledWith(2026)
    expect(plan).toEqual({
      found: true,
      year: 2026,
      topics: [
        {
          id: 't1',
          title: 'Kubernetes',
          startMonth: 2,
          endMonth: 4,
          status: 'IN_PROGRESS',
          overdue: true,
          done: 1,
          total: 2,
          subtopics: [
            { id: 's1', title: 'Pods', status: 'DONE' },
            { id: 's2', title: 'Helm', status: 'IN_PROGRESS' },
          ],
          materials: [{ id: 'm1', kind: 'BOOK', title: 'DDIA', url: '' }],
          currentSubtopic: { id: 's2', title: 'Helm' },
        },
        {
          id: 't2',
          title: 'Go',
          startMonth: 8,
          endMonth: 9,
          status: 'NOT_STARTED',
          overdue: false,
          done: 0,
          total: 0,
          subtopics: [],
          materials: [],
          currentSubtopic: null,
        },
      ],
    })
  })

  it('reads a year without a plan as not found, with no topics', async () => {
    vi.mocked(GetStudyPlan).mockResolvedValue({ found: false, year: 2028, topics: null } as never)

    expect(await getStudyPlan(2028)).toEqual({ found: false, year: 2028, topics: [] })
  })

  it('passes each change to its binding', async () => {
    vi.mocked(CreateStudyPlanTopic).mockResolvedValue('t9')
    vi.mocked(ToggleStudyPlanSubtopic).mockResolvedValue({ suggestCompletion: true } as never)
    const topic = { title: 'Go', startMonth: 8, endMonth: 10, status: 'NOT_STARTED' as const }
    const material = { kind: 'BOOK' as const, title: 'DDIA', url: 'https://x.dev' }

    await createStudyPlan(2028)
    await deleteStudyPlan(2027)
    expect(await createStudyPlanTopic(2026, topic)).toBe('t9')
    await updateStudyPlanTopic('t1', topic)
    await deleteStudyPlanTopic('t1')
    await addStudyPlanSubtopic('t1', 'Cache')
    await renameStudyPlanSubtopic('t1', 's1', 'Caching')
    await deleteStudyPlanSubtopic('t1', 's1')
    await moveStudyPlanSubtopic('t1', 's2', 'DOWN')
    await startStudyPlanSubtopic('t1', 's3')
    await stopStudyPlanSubtopic('t1', 's4')
    expect(await toggleStudyPlanSubtopic('t1', 's2')).toEqual({ suggestCompletion: true })
    await addStudyPlanMaterial('t1', material)
    await updateStudyPlanMaterial('m1', material)
    await deleteStudyPlanMaterial('m1')

    expect(CreateStudyPlan).toHaveBeenCalledWith(2028)
    expect(DeleteStudyPlan).toHaveBeenCalledWith(2027)
    expect(CreateStudyPlanTopic).toHaveBeenCalledWith(2026, topic)
    expect(UpdateStudyPlanTopic).toHaveBeenCalledWith('t1', topic)
    expect(DeleteStudyPlanTopic).toHaveBeenCalledWith('t1')
    expect(AddStudyPlanSubtopic).toHaveBeenCalledWith('t1', 'Cache')
    expect(RenameStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1', 'Caching')
    expect(DeleteStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1')
    expect(MoveStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's2', 'DOWN')
    expect(StartStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's3')
    expect(StopStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's4')
    expect(ToggleStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's2')
    expect(AddStudyPlanMaterial).toHaveBeenCalledWith('t1', material)
    expect(UpdateStudyPlanMaterial).toHaveBeenCalledWith('m1', material)
    expect(DeleteStudyPlanMaterial).toHaveBeenCalledWith('m1')
  })

  it('opens a material link in the external browser', () => {
    openStudyPlanLink('https://x.dev')

    expect(BrowserOpenURL).toHaveBeenCalledWith('https://x.dev')
  })
})

describe('studyPlanErrorMessage', () => {
  beforeEach(() => setLabLanguage('en'))

  it('shows the message of a known code, given as a string or an Error', () => {
    const invalidUrl =
      '{"code":"invalid_url","message":"the link must be an http or https address"}'

    expect(studyPlanErrorMessage(invalidUrl)).toBe('The link must be an http or https address.')
    expect(studyPlanErrorMessage(new Error(invalidUrl))).toBe(
      'The link must be an http or https address.',
    )
  })

  it('follows the profile language', () => {
    setLabLanguage('pt')

    expect(studyPlanErrorMessage('{"code":"empty_title","message":"title is required"}')).toBe(
      'O título é obrigatório.',
    )
    setLabLanguage('en')
  })

  it('reads an unknown code, a code that is not text or anything not coded as generic', () => {
    const generic = 'Something went wrong. Try again.'

    expect(studyPlanErrorMessage('{"code":"internal","message":"x"}')).toBe(generic)
    expect(studyPlanErrorMessage('{"code":42}')).toBe(generic)
    expect(studyPlanErrorMessage('{"message":"x"}')).toBe(generic)
    expect(studyPlanErrorMessage('null')).toBe(generic)
    expect(studyPlanErrorMessage('boom')).toBe(generic)
    expect(studyPlanErrorMessage(undefined)).toBe(generic)
  })
})
