import { describe, expect, it } from 'vitest'
import { NAVIGATION, type AppSection } from './navigation'

// The sidebar of specs/phases/phase-01-desktop-mvp/03-home-screen.md, in order.
const EXPECTED_IDS: AppSection[] = [
  'home',
  'study',
  'challenge',
  'quiz',
  'mindmap',
  'progress',
  'studyPlan',
  'documentation',
  'backup',
  'profile',
  'settings',
]

describe('NAVIGATION', () => {
  it('has exactly one entry per section, in sidebar order', () => {
    expect(NAVIGATION.map((item) => item.id)).toEqual(EXPECTED_IDS)
  })

  it('unlocks home, study, the architecture lab, the interactive test, the mind map, progress, the study plan, documentation, profile and settings', () => {
    const unlocked = NAVIGATION.filter((item) => item.status === 'unlocked').map((item) => item.id)
    expect(unlocked).toEqual([
      'home',
      'study',
      'challenge',
      'quiz',
      'mindmap',
      'progress',
      'studyPlan',
      'documentation',
      'backup',
      'profile',
      'settings',
    ])
  })

  it('lists no section that is not built yet, such as Flashcards and Interview', () => {
    expect(NAVIGATION.filter((item) => item.status === 'locked')).toEqual([])
  })

  it('has no Knowledge section, since knowledge comes only from documents imported into a study session', () => {
    expect(NAVIGATION.map((item) => item.id)).not.toContain('knowledge')
  })

  it('pins documentation, backup, profile and settings to the sidebar footer group, with profile directly above settings', () => {
    const footer = NAVIGATION.filter((item) => item.group === 'footer').map((item) => item.id)
    expect(footer).toEqual(['documentation', 'backup', 'profile', 'settings'])
  })

  it('describes the backup section without promising the profile or the key', () => {
    const item = NAVIGATION.find((entry) => entry.id === 'backup')
    expect(item?.label).toBe('Backup')
    expect(item?.description).toBe(
      'Save your study content to a backup file and restore it later. Your profile and OpenRouter key are never included.',
    )
  })

  it('names the challenge section Architecture Lab', () => {
    const item = NAVIGATION.find((entry) => entry.id === 'challenge')
    expect(item?.label).toBe('Architecture Lab')
    expect(item?.description).toBe(
      'Architecture challenges generated from what you studied, with a diagram and an evaluation.',
    )
  })

  it('puts the interactive test right after the architecture lab', () => {
    const ids = NAVIGATION.map((entry) => entry.id)
    expect(ids.indexOf('quiz') - ids.indexOf('challenge')).toBe(1)
    const item = NAVIGATION.find((entry) => entry.id === 'quiz')
    expect(item?.label).toBe('Interactive Test')
    expect(item?.group).toBe('primary')
    expect(item?.description.trim()).not.toBe('')
  })

  it('puts the mind map right after the interactive test', () => {
    const ids = NAVIGATION.map((entry) => entry.id)
    expect(ids.indexOf('mindmap') - ids.indexOf('quiz')).toBe(1)
    const item = NAVIGATION.find((entry) => entry.id === 'mindmap')
    expect(item?.label).toBe('Mind Map')
    expect(item?.group).toBe('primary')
    expect(item?.description.trim()).not.toBe('')
  })

  it('puts the study plan right after progress, labelled in English', () => {
    const ids = NAVIGATION.map((entry) => entry.id)
    expect(ids.indexOf('studyPlan') - ids.indexOf('progress')).toBe(1)
    const item = NAVIGATION.find((entry) => entry.id === 'studyPlan')
    expect(item?.label).toBe('Study Plan')
    expect(item?.group).toBe('primary')
    expect(item?.description.trim()).not.toBe('')
  })
})
