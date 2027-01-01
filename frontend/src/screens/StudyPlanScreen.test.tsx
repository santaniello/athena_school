import { act, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
  toggleStudyPlanSubtopic,
  updateStudyPlanMaterial,
  updateStudyPlanTopic,
  type StudyPlan,
  type StudyPlanTopic,
} from '@/lib/study-plan'
import { setLabLanguage } from '@/i18n'
import { studyPlanEn as en } from '@/i18n/locales/study-plan-en'
import StudyPlanScreen from './StudyPlanScreen'

vi.mock('@/lib/study-plan', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/study-plan')>()),
  getStudyPlan: vi.fn(),
  createStudyPlan: vi.fn(),
  deleteStudyPlan: vi.fn(),
  createStudyPlanTopic: vi.fn(),
  updateStudyPlanTopic: vi.fn(),
  deleteStudyPlanTopic: vi.fn(),
  addStudyPlanSubtopic: vi.fn(),
  renameStudyPlanSubtopic: vi.fn(),
  deleteStudyPlanSubtopic: vi.fn(),
  moveStudyPlanSubtopic: vi.fn(),
  startStudyPlanSubtopic: vi.fn(),
  stopStudyPlanSubtopic: vi.fn(),
  toggleStudyPlanSubtopic: vi.fn(),
  addStudyPlanMaterial: vi.fn(),
  updateStudyPlanMaterial: vi.fn(),
  deleteStudyPlanMaterial: vi.fn(),
  openStudyPlanLink: vi.fn(),
}))

const YEAR = new Date().getFullYear()

const KUBERNETES: StudyPlanTopic = {
  id: 't1',
  title: 'Kubernetes',
  startMonth: 2,
  endMonth: 4,
  status: 'IN_PROGRESS',
  overdue: true,
  done: 2,
  total: 3,
  subtopics: [
    { id: 's1', title: 'Pods', status: 'DONE' },
    { id: 's2', title: 'Services', status: 'DONE' },
    { id: 's3', title: 'Helm', status: 'PENDING' },
  ],
  materials: [
    { id: 'm1', kind: 'COURSE', title: 'K8s course', url: 'https://k8s.dev/course' },
    { id: 'm2', kind: 'BOOK', title: 'Kubernetes Up & Running', url: '' },
  ],
  currentSubtopic: null,
}

// Kubernetes while "Helm" is the subtopic in progress.
const KUBERNETES_ON_HELM: StudyPlanTopic = {
  ...KUBERNETES,
  subtopics: [
    { id: 's1', title: 'Pods', status: 'DONE' },
    { id: 's2', title: 'Services', status: 'PENDING' },
    { id: 's3', title: 'Helm', status: 'IN_PROGRESS' },
  ],
  currentSubtopic: { id: 's3', title: 'Helm' },
}

const GO: StudyPlanTopic = {
  id: 't2',
  title: 'Go concurrency',
  startMonth: 8,
  endMonth: 10,
  status: 'DROPPED',
  overdue: false,
  done: 0,
  total: 0,
  subtopics: [],
  materials: [],
  currentSubtopic: null,
}

function planOf(year: number, topics: StudyPlanTopic[]): StudyPlan {
  return { found: true, year, topics }
}

function noPlan(year: number): StudyPlan {
  return { found: false, year, topics: [] }
}

// Answers every year with a plan holding the given topics.
function plansWith(topics: StudyPlanTopic[]) {
  vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(planOf(year, topics)))
}

async function renderScreen() {
  const user = userEvent.setup()
  render(<StudyPlanScreen />)
  return user
}

function timelineRow(name: RegExp | string) {
  return screen.getByRole('button', { name })
}

// Opens a dropdown and picks the option shown with that name.
async function choose(user: ReturnType<typeof userEvent.setup>, select: HTMLElement, name: string) {
  await user.click(select)
  await user.click(await screen.findByRole('option', { name }))
}

// The names a dropdown offers, in order; it is closed again afterwards.
async function optionsOf(user: ReturnType<typeof userEvent.setup>, select: HTMLElement) {
  await user.click(select)
  const names = (await screen.findAllByRole('option')).map((option) => option.textContent)
  await user.keyboard('{Escape}')
  return names
}

function detail() {
  return within(screen.getByRole('region', { name: 'Topic detail' }))
}

// A promise the test settles by hand, to hold a call in flight.
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

// Every form submit the screen handles, to check none reloads the page.
let submits: Event[] = []
const recordSubmit = (event: Event) => submits.push(event)

describe('StudyPlanScreen', () => {
  afterEach(() => {
    document.removeEventListener('submit', recordSubmit)
    expect(submits.filter((event) => !event.defaultPrevented)).toEqual([])
  })

  beforeEach(() => {
    submits = []
    document.addEventListener('submit', recordSubmit)
    // Reset, not clear: a "once" result a test never used must not leak into the next.
    vi.resetAllMocks()
    setLabLanguage('en')
    plansWith([KUBERNETES, GO])
    vi.mocked(toggleStudyPlanSubtopic).mockResolvedValue({ suggestCompletion: false })
  })

  it('opens on the current year with its topics on the timeline and the first one selected', async () => {
    await renderScreen()

    expect(screen.getByText('Loading the plan...')).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: 'Study Plan' })).toBeInTheDocument()
    expect(
      screen.getByText('Plan freely what you will study this year and with which materials.'),
    ).toBeInTheDocument()
    expect(getStudyPlan).toHaveBeenCalledWith(YEAR)
    expect(
      within(screen.getByRole('group', { name: 'Plan year' })).getByText(String(YEAR)),
    ).toBeInTheDocument()

    const kubernetes = await screen.findByRole('button', { name: /Kubernetes/ })
    expect(kubernetes).toHaveAttribute('aria-pressed', 'true')
    expect(within(kubernetes).getByText('In progress')).toBeInTheDocument()
    expect(within(kubernetes).getByText('2/3')).toBeInTheDocument()
    expect(timelineRow(/Go concurrency/)).toHaveAttribute('aria-pressed', 'false')
    expect(detail().getByRole('textbox', { name: 'Topic' })).toHaveValue('Kubernetes')
  })

  it('draws a bar per topic over its months, colored by status', async () => {
    await renderScreen()

    const kubernetesBar = await screen.findByRole('img', { name: 'Kubernetes: Feb – Apr' })
    expect(kubernetesBar).toHaveAttribute('data-status', 'IN_PROGRESS')
    expect(kubernetesBar).toHaveStyle({ gridColumn: '2 / 5' })
    const goBar = screen.getByRole('img', { name: 'Go concurrency: Aug – Oct' })
    expect(goBar).toHaveAttribute('data-status', 'DROPPED')
    expect(goBar).toHaveAttribute('data-overdue', 'false')
    expect(screen.getAllByText('Jan').length).toBeGreaterThan(0)
  })

  it('writes the subtopic in progress inside the topic bar, whole on hover', async () => {
    plansWith([KUBERNETES_ON_HELM, GO])
    await renderScreen()

    const bar = await screen.findByRole('img', {
      name: 'Kubernetes: Feb – Apr. In progress: Helm',
    })
    expect(within(bar).getByTestId('bar-current')).toHaveTextContent('Helm')
    expect(bar).toHaveAttribute('title', 'Helm')
    const goBar = screen.getByRole('img', { name: 'Go concurrency: Aug – Oct' })
    expect(within(goBar).queryByTestId('bar-current')).not.toBeInTheDocument()
    expect(goBar).not.toHaveAttribute('title')
  })

  it('highlights the current month of the current year only', async () => {
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })
    const month = new Date().getMonth() + 1

    expect(screen.getByTestId(`month-${month}`)).toHaveAttribute('aria-current', 'date')

    await user.click(screen.getByRole('button', { name: 'Next year' }))
    await screen.findByText(String(YEAR + 1))
    expect(await screen.findByTestId(`month-${month}`)).not.toHaveAttribute('aria-current')
  })

  it('selects a topic when its row is clicked', async () => {
    const user = await renderScreen()

    await user.click(await screen.findByRole('button', { name: /Go concurrency/ }))

    expect(timelineRow(/Go concurrency/)).toHaveAttribute('aria-pressed', 'true')
    expect(detail().getByRole('textbox', { name: 'Topic' })).toHaveValue('Go concurrency')
  })

  it('moves one year back and forward', async () => {
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(screen.getByRole('button', { name: 'Previous year' }))
    expect(await screen.findByText(String(YEAR - 1))).toBeInTheDocument()
    expect(getStudyPlan).toHaveBeenLastCalledWith(YEAR - 1)

    await user.click(screen.getByRole('button', { name: 'Next year' }))
    await user.click(screen.getByRole('button', { name: 'Next year' }))
    expect(await screen.findByText(String(YEAR + 1))).toBeInTheDocument()
    expect(getStudyPlan).toHaveBeenLastCalledWith(YEAR + 1)
  })

  it('offers to create the plan of a year without one, and shows its empty timeline', async () => {
    const created = new Set<number>()
    vi.mocked(getStudyPlan).mockImplementation((year) =>
      Promise.resolve(year === YEAR || created.has(year) ? planOf(year, []) : noPlan(year)),
    )
    vi.mocked(createStudyPlan).mockImplementation((year) => {
      created.add(year)
      return Promise.resolve()
    })
    const user = await renderScreen()
    await screen.findByText(`No topics in ${YEAR} yet. Use “+ New topic” to start.`)

    await user.click(screen.getByRole('button', { name: 'Next year' }))
    await user.click(screen.getByRole('button', { name: 'Next year' }))
    expect(await screen.findByText(`No plan for ${YEAR + 2}`)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Delete plan' })).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: `Create plan ${YEAR + 2}` }))

    expect(createStudyPlan).toHaveBeenCalledWith(YEAR + 2)
    expect(
      await screen.findByText(`No topics in ${YEAR + 2} yet. Use “+ New topic” to start.`),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete plan' })).toBeInTheDocument()
  })

  it('asks before deleting the plan, naming the year and its topic count', async () => {
    let deleted = false
    vi.mocked(getStudyPlan).mockImplementation((year) =>
      Promise.resolve(deleted ? noPlan(year) : planOf(year, [KUBERNETES, GO])),
    )
    vi.mocked(deleteStudyPlan).mockImplementation(() => {
      deleted = true
      return Promise.resolve()
    })
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(screen.getByRole('button', { name: 'Delete plan' }))
    const confirm = within(await screen.findByRole('alertdialog'))
    expect(confirm.getByText(`Delete the ${YEAR} plan?`)).toBeInTheDocument()
    expect(
      confirm.getByText(`Delete the ${YEAR} plan and its 2 topics? This cannot be undone.`),
    ).toBeInTheDocument()
    await user.click(confirm.getByRole('button', { name: 'Cancel' }))
    expect(deleteStudyPlan).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: /Kubernetes/ })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Delete plan' }))
    await user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete' }),
    )

    expect(deleteStudyPlan).toHaveBeenCalledWith(YEAR)
    expect(await screen.findByRole('button', { name: `Create plan ${YEAR}` })).toBeInTheDocument()
  })

  it('shows the overdue badge, the outlined bar and the notice, and drops them once Done', async () => {
    let current = KUBERNETES
    vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(planOf(year, [current])))
    vi.mocked(updateStudyPlanTopic).mockImplementation((_id, input) => {
      current = { ...current, ...input, overdue: false }
      return Promise.resolve()
    })
    const user = await renderScreen()

    const row = await screen.findByRole('button', { name: /Kubernetes/ })
    expect(within(row).getByText('Overdue')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: /Kubernetes/ })).toHaveAttribute('data-overdue', 'true')
    expect(
      detail().getByText('The period ended in Apr and the topic is neither Done nor Dropped.'),
    ).toBeInTheDocument()

    await choose(user, detail().getByRole('combobox', { name: 'Status' }), 'Done')

    expect(updateStudyPlanTopic).toHaveBeenCalledWith('t1', {
      title: 'Kubernetes',
      startMonth: 2,
      endMonth: 4,
      status: 'DONE',
    })
    expect(await within(timelineRow(/Kubernetes/)).findByText('Done')).toBeInTheDocument()
    expect(within(timelineRow(/Kubernetes/)).queryByText('Overdue')).not.toBeInTheDocument()
    expect(screen.getByRole('img', { name: /Kubernetes/ })).toHaveAttribute('data-overdue', 'false')
    expect(detail().queryByText(/The period ended/)).not.toBeInTheDocument()
  })

  it('changes the months and the title of a topic', async () => {
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await choose(user, detail().getByRole('combobox', { name: 'Start' }), 'Mar')
    expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
      title: 'Kubernetes',
      startMonth: 3,
      endMonth: 4,
      status: 'IN_PROGRESS',
    })

    await choose(user, detail().getByRole('combobox', { name: 'End' }), 'Dec')
    expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
      title: 'Kubernetes',
      startMonth: 2,
      endMonth: 12,
      status: 'IN_PROGRESS',
    })

    const title = detail().getByRole('textbox', { name: 'Topic' })
    await user.clear(title)
    await user.type(title, 'K8s{Enter}')
    expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
      title: 'K8s',
      startMonth: 2,
      endMonth: 4,
      status: 'IN_PROGRESS',
    })
  })

  it('shows the backend error of a topic change', async () => {
    vi.mocked(updateStudyPlanTopic).mockRejectedValue(
      '{"code":"invalid_month_range","message":"x"}',
    )
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await choose(user, detail().getByRole('combobox', { name: 'Start' }), 'Sep')

    expect(await detail().findByRole('alert')).toHaveTextContent(
      'The start month must not be after the end month.',
    )
  })

  it('deletes a topic after a confirmation', async () => {
    let topics = [KUBERNETES, GO]
    vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(planOf(year, topics)))
    vi.mocked(deleteStudyPlanTopic).mockImplementation(() => {
      topics = [GO]
      return Promise.resolve()
    })
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(detail().getByRole('button', { name: 'Delete topic' }))
    const confirm = within(await screen.findByRole('alertdialog'))
    expect(confirm.getByText('Delete “Kubernetes”?')).toBeInTheDocument()
    await user.click(confirm.getByRole('button', { name: 'Delete' }))

    expect(deleteStudyPlanTopic).toHaveBeenCalledWith('t1')
    expect(await detail().findByDisplayValue('Go concurrency')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Kubernetes/ })).not.toBeInTheDocument()
  })

  it('creates a topic and selects it', async () => {
    let topics = [KUBERNETES]
    vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(planOf(year, topics)))
    vi.mocked(createStudyPlanTopic).mockImplementation(() => {
      topics = [KUBERNETES, GO]
      return Promise.resolve('t2')
    })
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(screen.getByRole('button', { name: '+ New topic' }))
    const dialog = within(await screen.findByRole('dialog'))
    expect(dialog.getByRole('heading', { name: 'New topic' })).toBeInTheDocument()
    expect(dialog.getByRole('button', { name: 'Close' })).toBeInTheDocument()
    const month = en.months[(new Date().getMonth() + 1) as keyof typeof en.months]
    expect(dialog.getByRole('combobox', { name: 'Start' })).toHaveTextContent(month)
    expect(dialog.getByRole('combobox', { name: 'End' })).toHaveTextContent(month)
    await user.type(dialog.getByRole('textbox', { name: 'Title' }), 'Go concurrency')
    await choose(user, dialog.getByRole('combobox', { name: 'Start' }), 'Aug')
    await choose(user, dialog.getByRole('combobox', { name: 'End' }), 'Oct')
    await user.click(dialog.getByRole('button', { name: 'Create' }))

    expect(createStudyPlanTopic).toHaveBeenCalledWith(YEAR, {
      title: 'Go concurrency',
      startMonth: 8,
      endMonth: 10,
      status: 'NOT_STARTED',
    })
    expect(await screen.findByRole('button', { name: /Go concurrency/ })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
  })

  it('creates a topic once however often Create is pressed while it saves', async () => {
    const creating = deferred<string>()
    vi.mocked(createStudyPlanTopic).mockReturnValueOnce(creating.promise)
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(screen.getByRole('button', { name: '+ New topic' }))
    const dialog = within(await screen.findByRole('dialog'))
    await user.type(dialog.getByRole('textbox', { name: 'Title' }), 'Go')
    const create = dialog.getByRole('button', { name: 'Create' })
    await user.click(create)
    fireEvent.submit(create.closest('form')!)

    expect(createStudyPlanTopic).toHaveBeenCalledTimes(1)
    expect(create).toBeDisabled()
    await act(async () => creating.reject('{"code":"empty_title","message":"x"}'))
    expect(create).toBeEnabled()
  })

  it('says a plan without topics has none when asking to delete it', async () => {
    plansWith([])
    const user = await renderScreen()
    await user.click(await screen.findByRole('button', { name: 'Delete plan' }))

    expect(
      within(await screen.findByRole('alertdialog')).getByText(
        `Delete the ${YEAR} plan? It has no topics.`,
      ),
    ).toBeInTheDocument()
  })

  it('says a plan without topics has none in Portuguese too', async () => {
    plansWith([])
    setLabLanguage('pt')
    const user = await renderScreen()
    await user.click(await screen.findByRole('button', { name: 'Excluir plano' }))

    expect(
      within(await screen.findByRole('alertdialog')).getByText(
        `Excluir o plano de ${YEAR}? Ele não tem assuntos.`,
      ),
    ).toBeInTheDocument()
    setLabLanguage('en')
  })

  it('keeps the new topic dialog open with the backend error', async () => {
    vi.mocked(createStudyPlanTopic).mockRejectedValue('{"code":"empty_title","message":"x"}')
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(screen.getByRole('button', { name: '+ New topic' }))
    const dialog = within(await screen.findByRole('dialog'))
    await user.click(dialog.getByRole('button', { name: 'Create' }))

    expect(await dialog.findByRole('alert')).toHaveTextContent('The title is required.')
  })

  describe('subtopics', () => {
    it('lists the checklist in order with its progress', async () => {
      await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      expect(detail().getAllByRole('checkbox')).toHaveLength(3)
      expect(detail().getByLabelText('Pods')).toBeChecked()
      expect(detail().getByLabelText('Helm')).not.toBeChecked()
      expect(detail().getByText('2/3 done')).toBeInTheDocument()
    })

    it('asks to mark the topic as Done when the last pending one is checked, and Not now changes nothing', async () => {
      vi.mocked(toggleStudyPlanSubtopic).mockResolvedValue({ suggestCompletion: true })
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByLabelText('Helm'))

      expect(toggleStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's3')
      const dialog = within(await screen.findByRole('alertdialog'))
      expect(dialog.getByText('All subtopics are done')).toBeInTheDocument()
      expect(dialog.getByText('Mark “Kubernetes” as Done?')).toBeInTheDocument()
      await user.click(dialog.getByRole('button', { name: 'Not now' }))

      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
      expect(updateStudyPlanTopic).not.toHaveBeenCalled()
    })

    it('marks the topic as Done from the completion dialog', async () => {
      vi.mocked(toggleStudyPlanSubtopic).mockResolvedValue({ suggestCompletion: true })
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByLabelText('Helm'))
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', {
          name: 'Mark as Done',
        }),
      )

      expect(updateStudyPlanTopic).toHaveBeenCalledWith('t1', {
        title: 'Kubernetes',
        startMonth: 2,
        endMonth: 4,
        status: 'DONE',
      })
    })

    it('does not ask when the backend does not suggest it', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByLabelText('Pods'))

      expect(toggleStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1')
      expect(getStudyPlan).toHaveBeenCalledTimes(2)
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    })

    it('moves, removes and adds subtopics', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const helm = within(detail().getByLabelText('Helm').closest('li') as HTMLElement)
      const pods = within(detail().getByLabelText('Pods').closest('li') as HTMLElement)

      await user.click(helm.getByRole('button', { name: 'Move up' }))
      expect(moveStudyPlanSubtopic).toHaveBeenLastCalledWith('t1', 's3', 'UP')
      await user.click(pods.getByRole('button', { name: 'Move down' }))
      expect(moveStudyPlanSubtopic).toHaveBeenLastCalledWith('t1', 's1', 'DOWN')
      await user.click(pods.getByRole('button', { name: 'Remove subtopic' }))
      expect(deleteStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1')

      const input = detail().getByRole('textbox', { name: 'New subtopic' })
      await user.type(input, 'Operators')
      await user.click(detail().getByRole('button', { name: 'Add subtopic' }))
      expect(addStudyPlanSubtopic).toHaveBeenCalledWith('t1', 'Operators')
      expect(input).toHaveValue('')
    })

    it('shows the order the backend returns after a move', async () => {
      let topic = KUBERNETES
      vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(planOf(year, [topic])))
      vi.mocked(moveStudyPlanSubtopic).mockImplementation(() => {
        const [pods, services, helm] = topic.subtopics
        topic = { ...topic, subtopics: [pods, helm, services] }
        return Promise.resolve()
      })
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      const helm = within(detail().getByLabelText('Helm').closest('li') as HTMLElement)
      await user.click(helm.getByRole('button', { name: 'Move up' }))

      await screen.findByText('Helm')
      const order = () =>
        detail()
          .getAllByRole('checkbox')
          .map((box) => (box.closest('li') as HTMLElement).textContent)
      await vi.waitFor(() => expect(order()[1]).toContain('Helm'))
      expect(order()[2]).toContain('Services')
    })

    it('renames a subtopic', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const pods = within(detail().getByLabelText('Pods').closest('li') as HTMLElement)

      await user.click(pods.getByRole('button', { name: 'Rename subtopic' }))
      const input = detail().getByRole('textbox', { name: 'Rename subtopic' })
      await user.clear(input)
      await user.type(input, 'Pods and Deployments{Enter}')

      expect(renameStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1', 'Pods and Deployments')
    })

    it('shows the backend error when adding fails', async () => {
      vi.mocked(addStudyPlanSubtopic).mockRejectedValue('{"code":"empty_title","message":"x"}')
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Add subtopic' }))

      expect(await detail().findByRole('alert')).toHaveTextContent('The title is required.')
    })
  })

  describe('materials', () => {
    it('lists the kind, the title and the link or "No link"', async () => {
      await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      const course = within(detail().getByText('K8s course').closest('li') as HTMLElement)
      expect(course.getByText('Course')).toBeInTheDocument()
      const book = within(
        detail().getByText('Kubernetes Up & Running').closest('li') as HTMLElement,
      )
      expect(book.getByText('Book')).toBeInTheDocument()
      expect(book.getByText('No link')).toBeInTheDocument()
    })

    it('opens a link in the external browser', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: /https:\/\/k8s\.dev\/course/ }))

      expect(openStudyPlanLink).toHaveBeenCalledWith('https://k8s.dev/course')
    })

    it('adds a material', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const form = within(detail().getByRole('form', { name: 'Add material' }))

      await choose(user, form.getByRole('combobox', { name: 'Kind' }), 'Article')
      await user.type(form.getByRole('textbox', { name: 'Title' }), 'Borg paper')
      await user.type(
        form.getByRole('textbox', { name: 'Link (optional, http/https)' }),
        'https://research.google/borg',
      )
      await user.click(form.getByRole('button', { name: 'Add' }))

      expect(addStudyPlanMaterial).toHaveBeenCalledWith('t1', {
        kind: 'ARTICLE',
        title: 'Borg paper',
        url: 'https://research.google/borg',
      })
      expect(form.getByRole('textbox', { name: 'Title' })).toHaveValue('')
    })

    it('shows the backend error for an invalid link and adds nothing', async () => {
      vi.mocked(addStudyPlanMaterial).mockRejectedValue(
        '{"code":"invalid_url","message":"the link must be an http or https address"}',
      )
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const form = within(detail().getByRole('form', { name: 'Add material' }))

      await user.type(form.getByRole('textbox', { name: 'Title' }), 'FTP mirror')
      await user.type(form.getByRole('textbox', { name: 'Link (optional, http/https)' }), 'ftp://x')
      await user.click(form.getByRole('button', { name: 'Add' }))

      expect(await form.findByRole('alert')).toHaveTextContent(
        'The link must be an http or https address.',
      )
      expect(form.getByRole('textbox', { name: 'Title' })).toHaveValue('FTP mirror')
      expect(getStudyPlan).toHaveBeenCalledTimes(1)
    })

    it('edits and deletes a material', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const book = within(
        detail().getByText('Kubernetes Up & Running').closest('li') as HTMLElement,
      )

      await user.click(book.getByRole('button', { name: 'Edit material' }))
      const form = within(detail().getByRole('form', { name: 'Edit material' }))
      expect(form.getByRole('textbox', { name: 'Title' })).toHaveValue('Kubernetes Up & Running')
      await user.type(
        form.getByRole('textbox', { name: 'Link (optional, http/https)' }),
        'https://oreilly.com/k8s',
      )
      await user.click(form.getByRole('button', { name: 'Save' }))
      expect(updateStudyPlanMaterial).toHaveBeenCalledWith('m2', {
        kind: 'BOOK',
        title: 'Kubernetes Up & Running',
        url: 'https://oreilly.com/k8s',
      })

      const course = within(detail().getByText('K8s course').closest('li') as HTMLElement)
      await user.click(course.getByRole('button', { name: 'Delete material' }))
      expect(deleteStudyPlanMaterial).toHaveBeenCalledWith('m1')
    })
  })

  describe('states', () => {
    it('shows the loading state again while another year is read, with its first topic selected', async () => {
      let finishNext: () => void = () => undefined
      vi.mocked(getStudyPlan).mockImplementation((year) =>
        year === YEAR
          ? Promise.resolve(planOf(year, [KUBERNETES, GO]))
          : new Promise((resolve) => (finishNext = () => resolve(planOf(year, [KUBERNETES, GO])))),
      )
      const user = await renderScreen()
      await user.click(await screen.findByRole('button', { name: /Go concurrency/ }))

      await user.click(screen.getByRole('button', { name: 'Next year' }))

      expect(screen.getByText('Loading the plan...')).toBeInTheDocument()
      finishNext()
      expect(await screen.findByRole('button', { name: /Kubernetes/ })).toHaveAttribute(
        'aria-pressed',
        'true',
      )
      expect(screen.queryByText('Loading the plan...')).not.toBeInTheDocument()
    })

    it('drops a read that finishes after the year changed', async () => {
      let finishStale: (plan: StudyPlan) => void = () => undefined
      vi.mocked(getStudyPlan).mockImplementation((year) =>
        year === YEAR
          ? new Promise((resolve) => (finishStale = resolve))
          : Promise.resolve(planOf(year, [GO])),
      )
      const user = await renderScreen()

      await user.click(screen.getByRole('button', { name: 'Next year' }))
      await screen.findByRole('button', { name: /Go concurrency/ })
      await act(async () => finishStale(planOf(YEAR, [KUBERNETES])))

      await vi.waitFor(() => expect(screen.getByText(String(YEAR + 1))).toBeInTheDocument())
      expect(screen.queryByRole('button', { name: /Kubernetes/ })).not.toBeInTheDocument()
    })

    it('drops a failed read that finishes after the year changed', async () => {
      let failStale: (err: Error) => void = () => undefined
      vi.mocked(getStudyPlan).mockImplementation((year) =>
        year === YEAR
          ? new Promise((_, reject) => (failStale = reject))
          : Promise.resolve(planOf(year, [GO])),
      )
      const user = await renderScreen()

      await user.click(screen.getByRole('button', { name: 'Next year' }))
      await screen.findByRole('button', { name: /Go concurrency/ })
      await act(async () => failStale(new Error('late')))

      await vi.waitFor(() => expect(screen.getByText(String(YEAR + 1))).toBeInTheDocument())
      expect(screen.queryByText('Could not load the plan.')).not.toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Go concurrency/ })).toBeInTheDocument()
    })

    it('says the plan could not be read, and reads it again on retry', async () => {
      let finishRetry: () => void = () => undefined
      vi.mocked(getStudyPlan)
        .mockRejectedValueOnce(new Error('boom'))
        .mockImplementationOnce(
          (year) =>
            new Promise((resolve) => (finishRetry = () => resolve(planOf(year, [KUBERNETES])))),
        )
      const user = await renderScreen()

      expect(await screen.findByText('Could not load the plan.')).toBeInTheDocument()
      await user.click(screen.getByRole('button', { name: 'Try again' }))

      expect(screen.getByText('Loading the plan...')).toBeInTheDocument()
      finishRetry()
      await screen.findByRole('button', { name: /Kubernetes/ })
      expect(screen.queryByText('Could not load the plan.')).not.toBeInTheDocument()
    })

    it('explains the empty year and shows neither it nor the empty timeline when there are topics', async () => {
      vi.mocked(getStudyPlan).mockImplementation((year) =>
        Promise.resolve(year === YEAR ? planOf(year, [KUBERNETES]) : noPlan(year)),
      )
      const user = await renderScreen()

      expect(await screen.findByRole('region', { name: 'Timeline' })).toBeInTheDocument()
      expect(screen.getByRole('heading', { name: 'Timeline' })).toBeInTheDocument()
      expect(screen.getByText('Topic', { selector: 'div' })).toBeInTheDocument()
      expect(screen.queryByText(/No plan for/)).not.toBeInTheDocument()
      expect(screen.queryByText(/No topics in/)).not.toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: 'Next year' }))
      expect(
        await screen.findByText(
          'Create the plan of the year and add topics with a period, subtopics and materials. Nothing from other years is copied.',
        ),
      ).toBeInTheDocument()
    })

    it('shows the error of a plan action and clears it with the next year', async () => {
      vi.mocked(deleteStudyPlan).mockRejectedValue('{"code":"plan_not_found","message":"x"}')
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(screen.getByRole('button', { name: 'Delete plan' }))
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete' }),
      )

      expect(await screen.findByRole('alert')).toHaveTextContent('This year has no plan.')
      expect(getStudyPlan).toHaveBeenCalledTimes(1)
      await user.click(screen.getByRole('button', { name: 'Next year' }))
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('clears the error of a plan action when the next one succeeds', async () => {
      vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(noPlan(year)))
      vi.mocked(createStudyPlan)
        .mockRejectedValueOnce('{"code":"plan_exists","message":"x"}')
        .mockResolvedValueOnce()
      const user = await renderScreen()

      await user.click(await screen.findByRole('button', { name: `Create plan ${YEAR}` }))
      expect(await screen.findByRole('alert')).toHaveTextContent('This year already has a plan.')
      await user.click(screen.getByRole('button', { name: `Create plan ${YEAR}` }))

      await vi.waitFor(() => expect(createStudyPlan).toHaveBeenCalledTimes(2))
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('closes the new topic dialog with Cancel and with Escape, creating nothing', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(screen.getByRole('button', { name: '+ New topic' }))
      const dialog = within(await screen.findByRole('dialog'))
      await user.click(dialog.getByRole('button', { name: 'Cancel' }))
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: '+ New topic' }))
      await screen.findByRole('dialog')
      await user.keyboard('{Escape}')
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
      expect(createStudyPlanTopic).not.toHaveBeenCalled()
    })
  })

  describe('topic detail', () => {
    it('offers the months and statuses by name', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      expect(await optionsOf(user, detail().getByRole('combobox', { name: 'Start' }))).toEqual([
        'Jan',
        'Feb',
        'Mar',
        'Apr',
        'May',
        'Jun',
        'Jul',
        'Aug',
        'Sep',
        'Oct',
        'Nov',
        'Dec',
      ])
      expect(await optionsOf(user, detail().getByRole('combobox', { name: 'Status' }))).toEqual([
        'Not started',
        'In progress',
        'Done',
        'Dropped',
      ])
      expect(detail().getByRole('button', { name: 'Delete topic' })).toHaveTextContent('Delete')
    })

    it('saves the title only on Enter or leaving it changed', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const title = detail().getByRole('textbox', { name: 'Topic' })

      await user.click(title)
      await user.tab()
      expect(updateStudyPlanTopic).not.toHaveBeenCalled()

      await user.type(title, 'XY')
      expect(updateStudyPlanTopic).not.toHaveBeenCalled()
      await user.tab()
      expect(updateStudyPlanTopic).toHaveBeenCalledWith('t1', {
        title: 'KubernetesXY',
        startMonth: 2,
        endMonth: 4,
        status: 'IN_PROGRESS',
      })
    })

    it('holds the month and status editors until a save and its refresh finish', async () => {
      const saving = deferred<void>()
      vi.mocked(updateStudyPlanTopic).mockReturnValueOnce(saving.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.type(detail().getByRole('textbox', { name: 'Topic' }), 'XY{Enter}')
      await user.tab()

      expect(updateStudyPlanTopic).toHaveBeenCalledTimes(1)
      expect(detail().getByRole('combobox', { name: 'Status' })).toBeDisabled()
      expect(detail().getByRole('combobox', { name: 'Start' })).toBeDisabled()
      expect(detail().getByRole('combobox', { name: 'End' })).toBeDisabled()
      await act(async () => saving.resolve())
      expect(detail().getByRole('combobox', { name: 'Status' })).toBeEnabled()
    })

    it('leaves the title as typed until the save on its way finishes', async () => {
      const saving = deferred<void>()
      vi.mocked(updateStudyPlanTopic).mockReturnValueOnce(saving.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const title = detail().getByRole('textbox', { name: 'Topic' })

      await user.type(title, 'X {Enter}')
      await user.type(title, 'Y ')
      await user.tab()

      expect(updateStudyPlanTopic).toHaveBeenCalledTimes(1)
      expect(title).toHaveValue('KubernetesX Y ')
      await act(async () => saving.resolve())
      expect(title).toHaveValue('KubernetesX Y')
    })

    it('saves a title left while another save was on its way, once that save finishes', async () => {
      const saving = deferred<void>()
      vi.mocked(updateStudyPlanTopic).mockReturnValueOnce(saving.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const title = detail().getByRole('textbox', { name: 'Topic' })

      await choose(user, detail().getByRole('combobox', { name: 'Status' }), 'Done')
      await user.type(title, 'X ')
      await user.tab()
      expect(updateStudyPlanTopic).toHaveBeenCalledTimes(1)
      await act(async () => saving.resolve())

      expect(updateStudyPlanTopic).toHaveBeenCalledTimes(2)
      expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
        title: 'KubernetesX',
        startMonth: 2,
        endMonth: 4,
        status: 'DONE',
      })
      expect(title).toHaveValue('KubernetesX')
      expect(detail().getByRole('combobox', { name: 'Status' })).toBeEnabled()
    })

    it('saves a title put back to the old one while the new one was being saved', async () => {
      const saving = deferred<void>()
      vi.mocked(updateStudyPlanTopic).mockReturnValueOnce(saving.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.type(detail().getByRole('textbox', { name: 'Topic' }), 'X{Enter}{Backspace}')
      await user.tab()
      await act(async () => saving.resolve())

      expect(vi.mocked(updateStudyPlanTopic).mock.calls.map(([, input]) => input.title)).toEqual([
        'KubernetesX',
        'Kubernetes',
      ])
    })

    it('saves the title once when Enter is followed by leaving the field', async () => {
      const saving = deferred<void>()
      vi.mocked(updateStudyPlanTopic).mockReturnValueOnce(saving.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.type(detail().getByRole('textbox', { name: 'Topic' }), 'X{Enter}')
      await user.tab()
      await act(async () => saving.resolve())

      expect(updateStudyPlanTopic).toHaveBeenCalledTimes(1)
    })

    it('saves the waiting title without the change that failed, and keeps its error', async () => {
      const saving = deferred<void>()
      vi.mocked(updateStudyPlanTopic).mockReturnValueOnce(saving.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await choose(user, detail().getByRole('combobox', { name: 'Status' }), 'Done')
      await user.type(detail().getByRole('textbox', { name: 'Topic' }), 'X')
      await user.tab()
      await act(async () => saving.reject('{"code":"internal","message":"x"}'))

      expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
        title: 'KubernetesX',
        startMonth: 2,
        endMonth: 4,
        status: 'IN_PROGRESS',
      })
      expect(detail().getByRole('alert')).toBeInTheDocument()
    })

    it('holds the editors until the newest read when a subtopic change reads the plan meanwhile', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const afterTopic = deferred<StudyPlan>()
      const afterSubtopic = deferred<StudyPlan>()
      vi.mocked(getStudyPlan)
        .mockReturnValueOnce(afterTopic.promise)
        .mockReturnValueOnce(afterSubtopic.promise)

      await choose(user, detail().getByRole('combobox', { name: 'Start' }), 'Mar')
      await user.click(detail().getByRole('checkbox', { name: 'Helm' }))
      await act(async () => afterTopic.resolve(planOf(YEAR, [KUBERNETES])))

      // The topic's own read was replaced by a newer one: still the old months.
      expect(detail().getByRole('combobox', { name: 'Status' })).toBeDisabled()
      await act(async () => afterSubtopic.resolve(planOf(YEAR, [{ ...KUBERNETES, startMonth: 3 }])))
      expect(detail().getByRole('combobox', { name: 'Status' })).toBeEnabled()
      await choose(user, detail().getByRole('combobox', { name: 'Status' }), 'Done')
      expect(updateStudyPlanTopic).toHaveBeenLastCalledWith(
        't1',
        expect.objectContaining({ startMonth: 3, status: 'DONE' }),
      )
    })

    it('sends the title on screen along with a status change', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const title = detail().getByRole('textbox', { name: 'Topic' })
      fireEvent.change(title, { target: { value: ' K8s ' } })

      await choose(user, detail().getByRole('combobox', { name: 'Status' }), 'Done')

      expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
        title: 'K8s',
        startMonth: 2,
        endMonth: 4,
        status: 'DONE',
      })
    })

    it('saves the title trimmed and shows it trimmed', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const title = detail().getByRole('textbox', { name: 'Topic' })

      await user.clear(title)
      await user.type(title, 'K8s {Enter}')
      expect(updateStudyPlanTopic).toHaveBeenLastCalledWith('t1', {
        title: 'K8s',
        startMonth: 2,
        endMonth: 4,
        status: 'IN_PROGRESS',
      })
      await vi.waitFor(() => expect(title).toHaveValue('K8s'))

      vi.mocked(updateStudyPlanTopic).mockClear()
      await user.clear(title)
      await user.type(title, ' Kubernetes {Enter}')
      expect(updateStudyPlanTopic).not.toHaveBeenCalled()
    })

    it('keeps the typed title when saving it fails', async () => {
      vi.mocked(updateStudyPlanTopic).mockRejectedValueOnce('{"code":"empty_title","message":"x"}')
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const title = detail().getByRole('textbox', { name: 'Topic' })

      await user.type(title, 'X {Enter}')
      await detail().findByRole('alert')

      expect(updateStudyPlanTopic).toHaveBeenCalledTimes(1)
      expect(title).toHaveValue('KubernetesX ')
    })

    it('clears the error of a topic change when the next one succeeds', async () => {
      vi.mocked(updateStudyPlanTopic)
        .mockRejectedValueOnce('{"code":"invalid_month_range","message":"x"}')
        .mockResolvedValueOnce()
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await choose(user, detail().getByRole('combobox', { name: 'Start' }), 'Sep')
      await detail().findByRole('alert')
      await choose(user, detail().getByRole('combobox', { name: 'Start' }), 'Jan')

      await vi.waitFor(() => expect(detail().queryByRole('alert')).not.toBeInTheDocument())
    })

    it('keeps the topic when its deletion is cancelled', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Delete topic' }))
      const confirm = within(await screen.findByRole('alertdialog'))
      expect(
        confirm.getByText('Its subtopics and materials are deleted too. This cannot be undone.'),
      ).toBeInTheDocument()
      await user.click(confirm.getByRole('button', { name: 'Cancel' }))

      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
      expect(deleteStudyPlanTopic).not.toHaveBeenCalled()
    })

    it('shows the error of a failed deletion, and clears it on the next one', async () => {
      vi.mocked(deleteStudyPlanTopic)
        .mockRejectedValueOnce('{"code":"topic_not_found","message":"x"}')
        .mockResolvedValueOnce()
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Delete topic' }))
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete' }),
      )
      expect(await detail().findByRole('alert')).toHaveTextContent('The topic no longer exists.')

      await user.click(detail().getByRole('button', { name: 'Delete topic' }))
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Delete' }),
      )
      await vi.waitFor(() => expect(deleteStudyPlanTopic).toHaveBeenCalledTimes(2))
      expect(detail().queryByRole('alert')).not.toBeInTheDocument()
    })

    it('shows empty checklist and materials for a topic without them', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      expect(detail().queryByText('No subtopics yet.')).not.toBeInTheDocument()
      expect(detail().queryByText('No materials yet.')).not.toBeInTheDocument()
      expect(detail().getByRole('heading', { name: 'Materials' })).toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: /Go concurrency/ }))

      expect(await detail().findByText('No subtopics yet.')).toBeInTheDocument()
      expect(detail().getByText('No materials yet.')).toBeInTheDocument()
    })
  })

  describe('subtopic details', () => {
    function item(title: string) {
      return within(detail().getByLabelText(title).closest('li') as HTMLElement)
    }

    it('cannot move the first one up nor the last one down', async () => {
      await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      expect(item('Pods').getByRole('button', { name: 'Move up' })).toBeDisabled()
      expect(item('Pods').getByRole('button', { name: 'Move down' })).toBeEnabled()
      expect(item('Services').getByRole('button', { name: 'Move up' })).toBeEnabled()
      expect(item('Services').getByRole('button', { name: 'Move down' })).toBeEnabled()
      expect(item('Helm').getByRole('button', { name: 'Move down' })).toBeDisabled()
    })

    it('names the add button and its placeholder', async () => {
      await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      expect(detail().getByRole('button', { name: 'Add subtopic' })).toHaveTextContent('Add')
      expect(detail().getByRole('textbox', { name: 'New subtopic' })).toHaveAttribute(
        'placeholder',
        'New subtopic (e.g. Cache — DDIA ch. 5)',
      )
    })

    it('swaps the title for an input while renaming, and back after saving', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(item('Pods').getByRole('button', { name: 'Rename subtopic' }))
      const pods = within(detail().getByRole('textbox', { name: 'Rename subtopic' }).closest('li')!)
      expect(pods.queryByRole('button', { name: 'Rename subtopic' })).not.toBeInTheDocument()
      await user.type(pods.getByRole('textbox', { name: 'Rename subtopic' }), '!')
      await user.click(pods.getByRole('button', { name: 'Save' }))

      expect(renameStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1', 'Pods!')
      await vi.waitFor(() =>
        expect(
          detail().queryByRole('textbox', { name: 'Rename subtopic' }),
        ).not.toBeInTheDocument(),
      )
    })

    it('keeps the checkbox named while its subtopic is being renamed', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(item('Pods').getByRole('button', { name: 'Rename subtopic' }))

      expect(detail().getByRole('checkbox', { name: 'Pods' })).toBeChecked()
    })

    it('keeps a title typed while the previous one was being added', async () => {
      const adding = deferred<void>()
      vi.mocked(addStudyPlanSubtopic).mockReturnValueOnce(adding.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const input = detail().getByRole('textbox', { name: 'New subtopic' })

      await user.type(input, 'A{Enter}')
      await user.type(input, 'B')
      await act(async () => adding.resolve())

      expect(addStudyPlanSubtopic).toHaveBeenCalledWith('t1', 'A')
      expect(input).toHaveValue('AB')

      await user.clear(input)
      await user.type(input, 'C{Enter}')
      await vi.waitFor(() => expect(input).toHaveValue(''))
    })

    it('keeps an edit opened while the previous rename was being saved', async () => {
      const renaming = deferred<void>()
      vi.mocked(renameStudyPlanSubtopic).mockReturnValueOnce(renaming.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(item('Pods').getByRole('button', { name: 'Rename subtopic' }))
      await user.type(detail().getByRole('textbox', { name: 'Rename subtopic' }), '!{Enter}')
      await user.click(item('Helm').getByRole('button', { name: 'Rename subtopic' }))
      await act(async () => renaming.resolve())

      expect(renameStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's1', 'Pods!')
      expect(detail().getByRole('textbox', { name: 'Rename subtopic' })).toHaveValue('Helm')
    })

    it('keeps the edit when its title changed while it was being saved', async () => {
      const renaming = deferred<void>()
      vi.mocked(renameStudyPlanSubtopic).mockReturnValueOnce(renaming.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(item('Pods').getByRole('button', { name: 'Rename subtopic' }))
      const input = detail().getByRole('textbox', { name: 'Rename subtopic' })
      await user.type(input, '!{Enter}')
      await user.type(input, '?')
      await act(async () => renaming.resolve())

      expect(detail().getByRole('textbox', { name: 'Rename subtopic' })).toHaveValue('Pods!?')
    })

    it('keeps the typed title when adding fails, and clears the error once it works', async () => {
      vi.mocked(addStudyPlanSubtopic)
        .mockRejectedValueOnce('{"code":"empty_title","message":"x"}')
        .mockResolvedValueOnce()
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const input = detail().getByRole('textbox', { name: 'New subtopic' })

      await user.type(input, '  ')
      await user.click(detail().getByRole('button', { name: 'Add subtopic' }))
      await detail().findByRole('alert')
      expect(input).toHaveValue('  ')

      await user.click(detail().getByRole('button', { name: 'Add subtopic' }))
      await vi.waitFor(() => expect(detail().queryByRole('alert')).not.toBeInTheDocument())
    })

    it('clears an earlier error once a check succeeds', async () => {
      vi.mocked(addStudyPlanSubtopic).mockRejectedValueOnce('{"code":"empty_title","message":"x"}')
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Add subtopic' }))
      await detail().findByRole('alert')
      await user.click(detail().getByLabelText('Pods'))

      await vi.waitFor(() => expect(detail().queryByRole('alert')).not.toBeInTheDocument())
    })

    it('marks the subtopic in progress and offers Start only on pending ones', async () => {
      plansWith([KUBERNETES_ON_HELM])
      await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const row = (title: string) => detail().getByLabelText(title).closest('li') as HTMLElement

      expect(row('Helm')).toHaveAttribute('data-status', 'IN_PROGRESS')
      expect(within(row('Helm')).getByText('In progress')).toBeInTheDocument()
      expect(within(row('Helm')).getByRole('button', { name: 'Stop Helm' })).toHaveTextContent(
        'Stop',
      )
      expect(within(row('Helm')).queryByRole('button', { name: /^Start/ })).not.toBeInTheDocument()
      expect(detail().getByLabelText('Helm')).not.toBeChecked()

      expect(row('Services')).toHaveAttribute('data-status', 'PENDING')
      expect(
        within(row('Services')).getByRole('button', { name: 'Start Services' }),
      ).toHaveTextContent('Start')
      expect(within(row('Services')).queryByText('In progress')).not.toBeInTheDocument()
      expect(
        within(row('Services')).queryByRole('button', { name: /^Stop/ }),
      ).not.toBeInTheDocument()

      expect(row('Pods')).toHaveAttribute('data-status', 'DONE')
      expect(detail().getByLabelText('Pods')).toBeChecked()
      expect(
        within(row('Pods')).queryByRole('button', { name: /^(Start|Stop)/ }),
      ).not.toBeInTheDocument()
    })

    it('starts a pending subtopic and reads the plan again', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Start Helm' }))

      expect(startStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's3')
      await vi.waitFor(() => expect(getStudyPlan).toHaveBeenCalledTimes(2))
    })

    it('stops the subtopic in progress and reads the plan again', async () => {
      plansWith([KUBERNETES_ON_HELM])
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Stop Helm' }))

      expect(stopStudyPlanSubtopic).toHaveBeenCalledWith('t1', 's3')
      await vi.waitFor(() => expect(getStudyPlan).toHaveBeenCalledTimes(2))
    })

    it('shows the error of a failed start', async () => {
      vi.mocked(startStudyPlanSubtopic).mockRejectedValue(
        '{"code":"subtopic_not_found","message":"x"}',
      )
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByRole('button', { name: 'Start Helm' }))

      expect(await detail().findByRole('alert')).toHaveTextContent('The subtopic no longer exists.')
    })

    it('shows the error of a failed check and opens no dialog', async () => {
      vi.mocked(toggleStudyPlanSubtopic).mockRejectedValue(
        '{"code":"subtopic_not_found","message":"x"}',
      )
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      await user.click(detail().getByLabelText('Helm'))

      expect(await detail().findByRole('alert')).toHaveTextContent('The subtopic no longer exists.')
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    })
  })

  describe('material details', () => {
    function form(name: string) {
      return within(detail().getByRole('form', { name }))
    }

    it('offers the kinds by name and Cancel only while editing', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })

      expect(
        await optionsOf(user, form('Add material').getByRole('combobox', { name: 'Kind' })),
      ).toEqual(['Course', 'Book', 'Article', 'Video', 'Other'])
      expect(form('Add material').queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument()

      const book = within(detail().getByText('Kubernetes Up & Running').closest('li')!)
      await user.click(book.getByRole('button', { name: 'Edit material' }))
      await user.click(form('Edit material').getByRole('button', { name: 'Cancel' }))

      expect(form('Add material').getByRole('textbox', { name: 'Title' })).toHaveValue('')
    })

    it('adds a material once and holds Edit while it saves', async () => {
      const adding = deferred<void>()
      vi.mocked(addStudyPlanMaterial).mockReturnValueOnce(adding.promise)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const add = form('Add material').getByRole('button', { name: 'Add' })

      await user.type(form('Add material').getByRole('textbox', { name: 'Title' }), 'DDIA')
      await user.click(add)
      fireEvent.submit(add.closest('form')!)

      expect(addStudyPlanMaterial).toHaveBeenCalledTimes(1)
      expect(add).toBeDisabled()
      for (const edit of detail().getAllByRole('button', { name: 'Edit material' }))
        expect(edit).toBeDisabled()
      await act(async () => adding.resolve())
      expect(add).toBeEnabled()
      expect(form('Add material').getByRole('textbox', { name: 'Title' })).toHaveValue('')
    })

    it('clears the error on retry, on Edit and on Cancel', async () => {
      const invalid = '{"code":"invalid_url","message":"x"}'
      vi.mocked(addStudyPlanMaterial).mockRejectedValue(invalid)
      vi.mocked(updateStudyPlanMaterial).mockRejectedValue(invalid)
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const book = within(detail().getByText('Kubernetes Up & Running').closest('li')!)

      await user.click(form('Add material').getByRole('button', { name: 'Add' }))
      await form('Add material').findByRole('alert')
      vi.mocked(addStudyPlanMaterial).mockResolvedValueOnce()
      await user.click(form('Add material').getByRole('button', { name: 'Add' }))
      await vi.waitFor(() => expect(detail().queryByRole('alert')).not.toBeInTheDocument())

      await user.click(form('Add material').getByRole('button', { name: 'Add' }))
      await form('Add material').findByRole('alert')
      await user.click(book.getByRole('button', { name: 'Edit material' }))
      expect(detail().queryByRole('alert')).not.toBeInTheDocument()

      await user.click(form('Edit material').getByRole('button', { name: 'Save' }))
      await form('Edit material').findByRole('alert')
      await user.click(form('Edit material').getByRole('button', { name: 'Cancel' }))
      expect(detail().queryByRole('alert')).not.toBeInTheDocument()
    })

    it('shows the error of a failed deletion and clears it on the next one', async () => {
      vi.mocked(deleteStudyPlanMaterial)
        .mockRejectedValueOnce('{"code":"material_not_found","message":"x"}')
        .mockResolvedValueOnce()
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const course = within(detail().getByText('K8s course').closest('li')!)

      await user.click(course.getByRole('button', { name: 'Delete material' }))
      expect(await detail().findByRole('alert')).toHaveTextContent('The material no longer exists.')
      expect(getStudyPlan).toHaveBeenCalledTimes(1)

      await user.click(course.getByRole('button', { name: 'Delete material' }))
      await vi.waitFor(() => expect(detail().queryByRole('alert')).not.toBeInTheDocument())
    })

    it('leaves editing when the material being edited is deleted, and only then', async () => {
      const user = await renderScreen()
      await screen.findByRole('button', { name: /Kubernetes/ })
      const book = within(detail().getByText('Kubernetes Up & Running').closest('li')!)
      const course = within(detail().getByText('K8s course').closest('li')!)

      await user.click(book.getByRole('button', { name: 'Edit material' }))
      await user.click(course.getByRole('button', { name: 'Delete material' }))
      await vi.waitFor(() => expect(deleteStudyPlanMaterial).toHaveBeenCalledWith('m1'))
      expect(form('Edit material').getByRole('textbox', { name: 'Title' })).toHaveValue(
        'Kubernetes Up & Running',
      )

      await user.click(book.getByRole('button', { name: 'Delete material' }))
      await vi.waitFor(() =>
        expect(form('Add material').getByRole('textbox', { name: 'Title' })).toHaveValue(''),
      )
    })
  })

  it('shows a retry when the plan cannot be read', async () => {
    vi.mocked(getStudyPlan).mockRejectedValueOnce(new Error('boom'))
    const user = await renderScreen()

    await user.click(await screen.findByRole('button', { name: 'Try again' }))

    expect(await screen.findByRole('button', { name: /Kubernetes/ })).toBeInTheDocument()
  })

  it('keeps the newest plan when an older read finishes last', async () => {
    const older = deferred<StudyPlan>()
    const newer = deferred<StudyPlan>()
    vi.mocked(getStudyPlan)
      .mockResolvedValueOnce(planOf(YEAR, [KUBERNETES]))
      .mockReturnValueOnce(older.promise)
      .mockReturnValueOnce(newer.promise)
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(detail().getByLabelText('Helm'))
    await user.click(detail().getByLabelText('Pods'))
    await act(async () => newer.resolve(planOf(YEAR, [{ ...KUBERNETES, title: 'Newest' }])))
    await act(async () => older.resolve(planOf(YEAR, [{ ...KUBERNETES, title: 'Oldest' }])))

    expect(screen.getByRole('button', { name: /Newest/ })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Oldest/ })).not.toBeInTheDocument()
  })

  it('keeps the screen on the newest plan when an older read fails last', async () => {
    const older = deferred<StudyPlan>()
    const newer = deferred<StudyPlan>()
    vi.mocked(getStudyPlan)
      .mockResolvedValueOnce(planOf(YEAR, [KUBERNETES]))
      .mockReturnValueOnce(older.promise)
      .mockReturnValueOnce(newer.promise)
    const user = await renderScreen()
    await screen.findByRole('button', { name: /Kubernetes/ })

    await user.click(detail().getByLabelText('Helm'))
    await user.click(detail().getByLabelText('Pods'))
    await act(async () => newer.resolve(planOf(YEAR, [{ ...KUBERNETES, title: 'Newest' }])))
    await act(async () => older.reject(new Error('boom')))

    expect(screen.getByRole('button', { name: /Newest/ })).toBeInTheDocument()
  })

  it('leaves a failure of one year off the screen of the next', async () => {
    const creating = deferred<void>()
    vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(noPlan(year)))
    vi.mocked(createStudyPlan).mockReturnValueOnce(creating.promise)
    const user = await renderScreen()

    await user.click(await screen.findByRole('button', { name: `Create plan ${YEAR}` }))
    await user.click(screen.getByRole('button', { name: 'Next year' }))
    await screen.findByRole('button', { name: `Create plan ${YEAR + 1}` })
    await act(async () => creating.reject('{"code":"plan_exists","message":"x"}'))

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('leaves an old failure off the screen when the user comes back to its year', async () => {
    const creating = deferred<void>()
    vi.mocked(getStudyPlan).mockImplementation((year) => Promise.resolve(noPlan(year)))
    vi.mocked(createStudyPlan).mockReturnValueOnce(creating.promise)
    const user = await renderScreen()

    await user.click(await screen.findByRole('button', { name: `Create plan ${YEAR}` }))
    await user.click(screen.getByRole('button', { name: 'Next year' }))
    await user.click(screen.getByRole('button', { name: 'Previous year' }))
    await screen.findByRole('button', { name: `Create plan ${YEAR}` })
    await act(async () => creating.reject('{"code":"plan_exists","message":"x"}'))

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('speaks Portuguese with the profile language pt', async () => {
    setLabLanguage('pt')
    await renderScreen()

    expect(await screen.findByRole('heading', { name: 'Plano de Estudo' })).toBeInTheDocument()
    const row = await screen.findByRole('button', { name: /Kubernetes/ })
    expect(within(row).getByText('Em andamento')).toBeInTheDocument()
    expect(within(row).getByText('Atrasado')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Excluir plano' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Subtemas' })).toBeInTheDocument()
    setLabLanguage('en')
  })
})
