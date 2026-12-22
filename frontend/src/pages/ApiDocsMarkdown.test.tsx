// @vitest-environment jsdom
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Markdown } from './ApiDocsPage'

afterEach(cleanup)

it('joins wrapped lines and renders lists, code and bold (issue #269)', () => {
  const { container } = render(<Markdown text={'One\nparagraph.\n\n- An amount in\n  **cents**.\n- A `code`.'} />)
  expect([...container.querySelectorAll('p')].map((p) => p.textContent)).toEqual(['One paragraph.', 'An amount in cents.', 'A code.'])
  expect(container.querySelectorAll('.docs-li')).toHaveLength(2)
  expect(container.querySelector('b')!.textContent).toBe('cents')
  expect(container.querySelector('code')!.textContent).toBe('code')
})
