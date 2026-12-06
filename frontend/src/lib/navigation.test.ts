import { describe, expect, it } from 'vitest'
import { NAVIGATION, type AppSection } from './navigation'

// The full roadmap IA from specs/phases/phase-01-desktop-mvp/03-home-screen.md
// — built once, in this order, so later phases only flip a status flag.
const EXPECTED_IDS: AppSection[] = [
  'home',
  'study',
  'challenge',
  'quiz',
  'mindmap',
  'progress',
  'studyPlan',
  'flashcards',
  'interview',
  'documentation',
  'profile',
  'settings',
]

describe('NAVIGATION', () => {
  it('has exactly one entry per roadmap section, in sidebar order', () => {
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
      'profile',
      'settings',
    ])
  })

  it('has no Knowledge section, since knowledge comes only from documents imported into a study session', () => {
    expect(NAVIGATION.map((item) => item.id)).not.toContain('knowledge')
  })

  it('pins documentation, profile and settings to the sidebar footer group, with profile directly above settings', () => {
    const footer = NAVIGATION.filter((item) => item.group === 'footer').map((item) => item.id)
    expect(footer).toEqual(['documentation', 'profile', 'settings'])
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

  it('gives every locked item a non-empty description for the coming-soon panel', () => {
    const locked = NAVIGATION.filter((item) => item.status === 'locked')
    expect(locked.every((item) => item.description.trim().length > 0)).toBe(true)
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
