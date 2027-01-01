import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { ComingSoonPanel } from './coming-soon-panel'
import { NAVIGATION, type NavItem } from '@/lib/navigation'

// No section is locked today, so the test makes one.
const lockedItem: NavItem = {
  ...NAVIGATION.find((item) => item.id === 'home')!,
  label: 'Future section',
  phase: 9,
  status: 'locked',
}

describe('ComingSoonPanel', () => {
  it('shows the section title, ship phase and description', () => {
    // Given a locked nav item
    render(<ComingSoonPanel item={lockedItem} />)

    // Then its title, phase and description are all shown
    expect(screen.getByRole('heading', { name: 'Future section' })).toBeInTheDocument()
    expect(screen.getByText('Planned for Phase 9')).toBeInTheDocument()
    expect(screen.getByText(lockedItem.description)).toBeInTheDocument()
  })
})
