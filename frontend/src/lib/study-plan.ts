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
import i18n, { STUDY_PLAN_NAMESPACE } from '@/i18n'

// The yearly study plan. The backend owns every rule (overdue, progress,
// ordering, the completion suggestion, link validation); this module only
// wraps its bindings. See specs/phases/phase-08-study-plan/02-study-plan-screen.md.

export type StudyPlanStatus = 'NOT_STARTED' | 'IN_PROGRESS' | 'DONE' | 'DROPPED'
export type MaterialKind = 'COURSE' | 'BOOK' | 'ARTICLE' | 'VIDEO' | 'OTHER'
export type MoveDirection = 'UP' | 'DOWN'
// At most one subtopic of a topic is IN_PROGRESS; the backend enforces it.
export type SubtopicStatus = 'PENDING' | 'IN_PROGRESS' | 'DONE'

export const STUDY_PLAN_STATUSES: StudyPlanStatus[] = [
  'NOT_STARTED',
  'IN_PROGRESS',
  'DONE',
  'DROPPED',
]
export const MATERIAL_KINDS: MaterialKind[] = ['COURSE', 'BOOK', 'ARTICLE', 'VIDEO', 'OTHER']

export interface StudyPlanSubtopic {
  id: string
  title: string
  status: SubtopicStatus
}

// url is '' when the material has no link.
export interface StudyPlanMaterial {
  id: string
  kind: MaterialKind
  title: string
  url: string
}

// A topic with what the backend derives on read: overdue, done/total and the
// subtopic in progress (null when none).
export interface StudyPlanTopic {
  id: string
  title: string
  startMonth: number
  endMonth: number
  status: StudyPlanStatus
  overdue: boolean
  done: number
  total: number
  subtopics: StudyPlanSubtopic[]
  materials: StudyPlanMaterial[]
  currentSubtopic: { id: string; title: string } | null
}

// The plan of a year; found is false when the year has no plan. Topics come in
// the timeline's order.
export interface StudyPlan {
  found: boolean
  year: number
  topics: StudyPlanTopic[]
}

export interface StudyPlanTopicInput {
  title: string
  startMonth: number
  endMonth: number
  status: StudyPlanStatus
}

export interface StudyPlanMaterialInput {
  kind: MaterialKind
  title: string
  url: string
}

export async function getStudyPlan(year: number): Promise<StudyPlan> {
  const result = await GetStudyPlan(year)
  return {
    found: result.found,
    year: result.year,
    topics: (result.topics ?? []).map((topic) => ({
      id: topic.id,
      title: topic.title,
      startMonth: topic.startMonth,
      endMonth: topic.endMonth,
      status: topic.status as StudyPlanStatus,
      overdue: topic.overdue,
      done: topic.done,
      total: topic.total,
      subtopics: topic.subtopics.map((subtopic) => ({
        id: subtopic.id,
        title: subtopic.title,
        status: subtopic.status as SubtopicStatus,
      })),
      materials: topic.materials.map((material) => ({
        id: material.id,
        kind: material.kind as MaterialKind,
        title: material.title,
        url: material.url,
      })),
      currentSubtopic: topic.currentSubtopic
        ? { id: topic.currentSubtopic.id, title: topic.currentSubtopic.title }
        : null,
    })),
  }
}

export function createStudyPlan(year: number): Promise<void> {
  return CreateStudyPlan(year)
}

export function deleteStudyPlan(year: number): Promise<void> {
  return DeleteStudyPlan(year)
}

// Returns the id of the new topic.
export function createStudyPlanTopic(year: number, input: StudyPlanTopicInput): Promise<string> {
  return CreateStudyPlanTopic(year, input)
}

export function updateStudyPlanTopic(topicId: string, input: StudyPlanTopicInput): Promise<void> {
  return UpdateStudyPlanTopic(topicId, input)
}

export function deleteStudyPlanTopic(topicId: string): Promise<void> {
  return DeleteStudyPlanTopic(topicId)
}

export function addStudyPlanSubtopic(topicId: string, title: string): Promise<void> {
  return AddStudyPlanSubtopic(topicId, title)
}

export function renameStudyPlanSubtopic(
  topicId: string,
  subtopicId: string,
  title: string,
): Promise<void> {
  return RenameStudyPlanSubtopic(topicId, subtopicId, title)
}

export function deleteStudyPlanSubtopic(topicId: string, subtopicId: string): Promise<void> {
  return DeleteStudyPlanSubtopic(topicId, subtopicId)
}

export function moveStudyPlanSubtopic(
  topicId: string,
  subtopicId: string,
  direction: MoveDirection,
): Promise<void> {
  return MoveStudyPlanSubtopic(topicId, subtopicId, direction)
}

// Makes the subtopic the topic's one in progress; the previous one goes back to pending.
export function startStudyPlanSubtopic(topicId: string, subtopicId: string): Promise<void> {
  return StartStudyPlanSubtopic(topicId, subtopicId)
}

// Leaves the topic with no subtopic in progress.
export function stopStudyPlanSubtopic(topicId: string, subtopicId: string): Promise<void> {
  return StopStudyPlanSubtopic(topicId, subtopicId)
}

// suggestCompletion is true when the check completed the checklist of a topic
// not yet Done: the screen then asks whether to mark it as Done.
export async function toggleStudyPlanSubtopic(
  topicId: string,
  subtopicId: string,
): Promise<{ suggestCompletion: boolean }> {
  const result = await ToggleStudyPlanSubtopic(topicId, subtopicId)
  return { suggestCompletion: result.suggestCompletion }
}

export function addStudyPlanMaterial(
  topicId: string,
  input: StudyPlanMaterialInput,
): Promise<void> {
  return AddStudyPlanMaterial(topicId, input)
}

export function updateStudyPlanMaterial(
  materialId: string,
  input: StudyPlanMaterialInput,
): Promise<void> {
  return UpdateStudyPlanMaterial(materialId, input)
}

export function deleteStudyPlanMaterial(materialId: string): Promise<void> {
  return DeleteStudyPlanMaterial(materialId)
}

// Opens a material's link in the external browser, never inside the app.
export function openStudyPlanLink(url: string): void {
  BrowserOpenURL(url)
}

// The codes that have their own message; any other one reads as generic.
const ERROR_CODES = [
  'plan_exists',
  'plan_not_found',
  'topic_not_found',
  'subtopic_not_found',
  'material_not_found',
  'empty_title',
  'invalid_month_range',
  'invalid_status',
  'invalid_material_kind',
  'invalid_url',
  'invalid_direction',
  'invalid_input',
  'unavailable',
]

// Wails rejects with the Go error's text, as a string or wrapped in an Error;
// for the study plan bindings it is {"code": "...", "message": "..."}.
function errorCode(err: unknown): unknown {
  const raw = err instanceof Error ? err.message : String(err)
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    // not JSON: not a coded error
  }
  return (parsed as { code?: unknown } | null | undefined)?.code
}

// The backend's error as a message in the profile's language.
export function studyPlanErrorMessage(err: unknown): string {
  const code = errorCode(err)
  const known = ERROR_CODES.find((candidate) => candidate === code)
  return i18n.t(known ? `errors.${known}` : 'errors.generic', { ns: STUDY_PLAN_NAMESPACE })
}
