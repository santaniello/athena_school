import { describe, expect, it } from 'vitest'
import i18n, { setLabLanguage, toLabLanguage } from '@/i18n'
import { en } from './locales/en'
import { pt } from './locales/pt'
import { mindmapEn } from './locales/mindmap-en'
import { mindmapPt } from './locales/mindmap-pt'
import { quizEn } from './locales/quiz-en'
import { quizPt } from './locales/quiz-pt'
import { progressEn } from './locales/progress-en'
import { progressPt } from './locales/progress-pt'
import { progressTabEn } from './locales/progress-tab-en'
import { progressTabPt } from './locales/progress-tab-pt'
import { materialsEn } from './locales/materials-en'
import { materialsPt } from './locales/materials-pt'
import { learningSummaryEn } from './locales/learning-summary-en'
import { learningSummaryPt } from './locales/learning-summary-pt'
import { studyPlanEn } from './locales/study-plan-en'
import { studyPlanPt } from './locales/study-plan-pt'

// The dotted path of every string of a locale.
function keysOf(tree: object, prefix = ''): string[] {
  return Object.entries(tree).flatMap(([key, value]) =>
    typeof value === 'object' && value !== null
      ? keysOf(value, `${prefix}${key}.`)
      : [`${prefix}${key}`],
  )
}

// A {{placeholder}} the string uses, in order.
function placeholdersOf(text: string): string[] {
  return [...text.matchAll(/{{(\w+)}}/g)].map((match) => match[1]).sort()
}

function leaves(tree: object, prefix = ''): [string, string][] {
  return Object.entries(tree).flatMap(([key, value]): [string, string][] =>
    typeof value === 'object' && value !== null
      ? leaves(value, `${prefix}${key}.`)
      : [[`${prefix}${key}`, String(value)]],
  )
}

describe('locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(pt).sort()).toEqual(keysOf(en).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(en))
    for (const [key, text] of leaves(pt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })
})

describe('quiz locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(quizPt).sort()).toEqual(keysOf(quizEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(quizEn))
    for (const [key, text] of leaves(quizPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the quiz namespace', () => {
    expect(i18n.t('catalog.title', { ns: 'quiz' })).toBe('Interactive Test')
    setLabLanguage('pt')
    expect(i18n.t('catalog.title', { ns: 'quiz' })).toBe('Teste Interativo')
  })
})

describe('progress tab locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(progressTabPt).sort()).toEqual(keysOf(progressTabEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(progressTabEn))
    for (const [key, text] of leaves(progressTabPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the progressTab namespace', () => {
    setLabLanguage('en')
    expect(i18n.t('status.STABLE', { ns: 'progressTab' })).toBe('Stable')
    setLabLanguage('pt')
    expect(i18n.t('status.STABLE', { ns: 'progressTab' })).toBe('Estável')
    setLabLanguage('en')
  })
})

describe('toLabLanguage', () => {
  it('maps the profile language, and anything else to English', () => {
    expect(toLabLanguage('pt')).toBe('pt')
    expect(toLabLanguage('en')).toBe('en')
    expect(toLabLanguage('')).toBe('en')
    expect(toLabLanguage(undefined)).toBe('en')
    expect(toLabLanguage('fr')).toBe('en')
  })
})

describe('setLabLanguage', () => {
  it('switches the language and back', () => {
    setLabLanguage('pt')
    expect(i18n.t('common.cancel')).toBe('Cancelar')

    setLabLanguage('en')
    expect(i18n.t('common.cancel')).toBe('Cancel')
  })

  it('goes back to English when the profile has no language', () => {
    setLabLanguage('pt')

    setLabLanguage(undefined)

    expect(i18n.language).toBe('en')
  })
})

describe('mind map locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(mindmapPt).sort()).toEqual(keysOf(mindmapEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(mindmapEn))
    for (const [key, text] of leaves(mindmapPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the mind map namespace', () => {
    setLabLanguage('en')
    expect(i18n.t('catalog.generate', { ns: 'mindmap' })).toBe('Generate mind map with AI')
    setLabLanguage('pt')
    expect(i18n.t('catalog.generate', { ns: 'mindmap' })).toBe('Gerar mapa mental com IA')
    setLabLanguage('en')
  })
})

describe('progress locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(progressPt).sort()).toEqual(keysOf(progressEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(progressEn))
    for (const [key, text] of leaves(progressPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the progress namespace', () => {
    expect(i18n.t('title', { ns: 'progress' })).toBe('Session progress')
    setLabLanguage('pt')
    expect(i18n.t('title', { ns: 'progress' })).toBe('Progresso da sessão')
  })
})

describe('materials locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(materialsPt).sort()).toEqual(keysOf(materialsEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(materialsEn))
    for (const [key, text] of leaves(materialsPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the materials namespace', () => {
    setLabLanguage('en')
    expect(i18n.t('title', { ns: 'materials' })).toBe('Session materials')
    setLabLanguage('pt')
    expect(i18n.t('title', { ns: 'materials' })).toBe('Materiais da sessão')
    setLabLanguage('en')
  })
})

describe('learning summary locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(learningSummaryPt).sort()).toEqual(keysOf(learningSummaryEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(learningSummaryEn))
    for (const [key, text] of leaves(learningSummaryPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the learning summary namespace', () => {
    setLabLanguage('en')
    expect(i18n.t('title', { ns: 'learningSummary' })).toBe('Learning summary')
    setLabLanguage('pt')
    expect(i18n.t('title', { ns: 'learningSummary' })).toBe('Resumo do aprendizado')
    setLabLanguage('en')
  })
})

describe('study plan locales', () => {
  it('have the same keys in English and Portuguese', () => {
    expect(keysOf(studyPlanPt).sort()).toEqual(keysOf(studyPlanEn).sort())
  })

  it('use the same placeholders in both languages', () => {
    const english = new Map(leaves(studyPlanEn))
    for (const [key, text] of leaves(studyPlanPt)) {
      expect(placeholdersOf(text), key).toEqual(placeholdersOf(english.get(key) ?? ''))
    }
  })

  it('follow the profile language through the studyPlan namespace', () => {
    setLabLanguage('en')
    expect(i18n.t('title', { ns: 'studyPlan' })).toBe('Study Plan')
    setLabLanguage('pt')
    expect(i18n.t('title', { ns: 'studyPlan' })).toBe('Plano de Estudo')
    setLabLanguage('en')
  })
})
