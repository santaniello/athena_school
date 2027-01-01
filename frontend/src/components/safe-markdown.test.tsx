import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { SafeMarkdown } from './safe-markdown'

describe('SafeMarkdown', () => {
  it('renders GitHub-flavored Markdown such as tables', () => {
    render(<SafeMarkdown content={'| Policy | Evicts |\n|---|---|\n| LRU | least recent |'} />)

    expect(screen.getByRole('table')).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: 'least recent' })).toBeInTheDocument()
  })

  it('flattens links and replaces images by their alt text', () => {
    render(
      <SafeMarkdown content={'see [docs](https://example.com) ![tracker](https://x.test/a.png)'} />,
    )

    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(document.querySelector('img')).toBeNull()
    expect(screen.getByText('docs')).toBeInTheDocument()
    expect(screen.getByText('tracker')).toBeInTheDocument()
  })
})
