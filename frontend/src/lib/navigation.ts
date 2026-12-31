import type { LucideIcon } from 'lucide-react'
import {
  BookOpen,
  ClipboardCheck,
  DatabaseBackup,
  FileText,
  Home,
  Layers,
  MessagesSquare,
  Network,
  Settings,
  Target,
  TrendingUp,
  User,
} from 'lucide-react'

// The full product roadmap (Phases 1-7), collapsed to the sidebar's nine
// sections. See specs/phases/phase-01-desktop-mvp/03-home-screen.md — the
// sidebar is built once for the whole roadmap; unbuilt sections stay
// visible but locked instead of being added later.
export type AppSection =
  | 'home'
  | 'study'
  | 'challenge'
  | 'quiz'
  | 'mindmap'
  | 'progress'
  | 'flashcards'
  | 'interview'
  | 'documentation'
  | 'backup'
  | 'profile'
  | 'settings'

export type NavStatus = 'unlocked' | 'locked'

export interface NavItem {
  id: AppSection
  label: string
  icon: LucideIcon
  phase: number
  status: NavStatus
  group: 'primary' | 'footer'
  // Shown on the ComingSoonPanel when the section is locked.
  description: string
}

export const NAVIGATION: NavItem[] = [
  {
    id: 'home',
    label: 'Home',
    icon: Home,
    phase: 1,
    status: 'unlocked',
    group: 'primary',
    description: 'Your starting point in Athena.',
  },
  {
    id: 'study',
    label: 'Study',
    icon: BookOpen,
    phase: 1,
    status: 'unlocked',
    group: 'primary',
    description: 'Guided, personalized study sessions with streaming AI responses and feedback.',
  },
  {
    id: 'challenge',
    label: 'Architecture Lab',
    icon: Target,
    phase: 3,
    status: 'unlocked',
    group: 'primary',
    description:
      'Architecture challenges generated from what you studied, with a diagram and an evaluation.',
  },
  {
    id: 'quiz',
    label: 'Interactive Test',
    icon: ClipboardCheck,
    phase: 3,
    status: 'unlocked',
    group: 'primary',
    description:
      'Tests made from what you studied in a session, graded from 0 to 10, with every attempt kept.',
  },
  {
    id: 'mindmap',
    label: 'Mind Map',
    icon: Network,
    phase: 3,
    status: 'unlocked',
    group: 'primary',
    description:
      'Mind maps made from what you studied in a session, that you can edit, update and delete.',
  },
  {
    id: 'progress',
    label: 'Progress',
    icon: TrendingUp,
    phase: 5,
    status: 'unlocked',
    group: 'primary',
    description:
      'Every study session as a topic, with its latest quiz and Arch Lab scores and a status.',
  },
  {
    id: 'flashcards',
    label: 'Flashcards',
    icon: Layers,
    phase: 3,
    status: 'locked',
    group: 'primary',
    description: 'Spaced repetition review of what you study.',
  },
  {
    id: 'interview',
    label: 'Interview',
    icon: MessagesSquare,
    phase: 4,
    status: 'locked',
    group: 'primary',
    description: 'Progressive mock interview with a timer and a final evaluation report.',
  },
  {
    id: 'documentation',
    label: 'Documentation',
    icon: FileText,
    phase: 1,
    status: 'unlocked',
    group: 'footer',
    description: 'What Athena is for, how study sessions work, and what the Knowledge Engine adds.',
  },
  {
    id: 'backup',
    label: 'Backup',
    icon: DatabaseBackup,
    phase: 1,
    status: 'unlocked',
    group: 'footer',
    description:
      'Save your study content to a backup file and restore it later. Your profile and OpenRouter key are never included.',
  },
  {
    id: 'profile',
    label: 'Profile',
    icon: User,
    phase: 1,
    status: 'unlocked',
    group: 'footer',
    description:
      'Name, assistant name, focus area, experience level, study style and assistant language.',
  },
  {
    id: 'settings',
    label: 'Settings',
    icon: Settings,
    phase: 1,
    status: 'unlocked',
    group: 'footer',
    description: 'OpenRouter key and local data.',
  },
]
