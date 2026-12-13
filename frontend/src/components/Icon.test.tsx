import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Icon } from './Icon'

describe('Icon (issue #217)', () => {
  it('draws a known name', () => {
    const { container } = render(<Icon name="wallet" />)
    expect(container.querySelector('svg')?.getAttribute('class')).toContain('wallet')
  })
  it('falls back to the tag for any other name, even an object’s own', () => {
    for (const name of ['nope', 'constructor', 'toString', '__proto__', 'hasOwnProperty']) {
      const { container, unmount } = render(<Icon name={name} />)
      expect(container.querySelector('svg')?.getAttribute('class'), name).toContain('tag')
      unmount()
    }
  })
})
