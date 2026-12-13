import { render } from '@testing-library/react'
import { Search } from 'lucide-react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { SearchBox } from './Shell'

describe('SearchBox with its own value', () => {
  it('draws the same field the pages drew by hand', () => {
    const own = render(
      <MemoryRouter>
        <SearchBox placeholder="Cerca esercente" value="caffe" onChange={() => {}} />
      </MemoryRouter>,
    ).container.innerHTML
    const byHand = render(
      <label className="btn search">
        <Search />
        <input className="search-input" placeholder="Cerca esercente" value="caffe" onChange={() => {}} />
      </label>,
    ).container.innerHTML
    expect(own).toBe(byHand)
  })
})
