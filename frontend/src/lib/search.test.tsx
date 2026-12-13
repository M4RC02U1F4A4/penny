import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Highlight, fold, matches } from './search'

describe('search', () => {
  it('folds case and accents', () => {
    expect(fold('Caffè Roma')).toBe('caffe roma')
    expect(fold('ÉTÉ')).toBe('ete')
  })

  it('matches ignoring case and accents, either way round', () => {
    expect(matches('Caffè Roma', 'caffe')).toBe(true)
    expect(matches('Caffe Roma', 'CAFFÈ')).toBe(true)
    expect(matches('Supermercato', 'caffe')).toBe(false)
    expect(matches('Supermercato', '')).toBe(true)
  })

  it('marks the matched part of the text, accents kept', () => {
    const { container } = render(<span><Highlight text="Caffè Roma" query=" caffe " /></span>)
    expect(container.innerHTML).toBe('<span><mark>Caffè</mark> Roma</span>')
  })

  it('leaves the text as it is without a match or a query', () => {
    expect(render(<span><Highlight text="Supermercato" query="caffe" /></span>).container.innerHTML).toBe('<span>Supermercato</span>')
    expect(render(<span><Highlight text="Supermercato" query="  " /></span>).container.innerHTML).toBe('<span>Supermercato</span>')
  })
})
