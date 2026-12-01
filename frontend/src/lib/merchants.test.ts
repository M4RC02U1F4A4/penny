import { describe, expect, it } from 'vitest'
import { categoryFromMerchant } from './merchants'

describe('categoryFromMerchant (issue #155)', () => {
  const merchants = [
    { name: 'Supermercato', last_category_id: 'spesa' },
    { name: 'Edicola', last_category_id: null },
    { name: 'Rimborsi', last_category_id: 'cashback' },
  ]
  const categories = [{ id: 'spesa', system_key: null }, { id: 'casa', system_key: null }, { id: 'cashback', system_key: 'cashback' }]
  it('fills an empty category with the merchant’s last one, whatever the case of the name', () => {
    expect(categoryFromMerchant('supermercato ', '', merchants, categories)).toBe('spesa')
  })
  it('never replaces a category already chosen', () => {
    expect(categoryFromMerchant('Supermercato', 'casa', merchants, categories)).toBe('casa')
  })
  it('leaves it empty for a new merchant, one with no category, or a system category', () => {
    expect(categoryFromMerchant('Pizzeria Il Forno', '', merchants, categories)).toBe('')
    expect(categoryFromMerchant('Edicola', '', merchants, categories)).toBe('')
    expect(categoryFromMerchant('Rimborsi', '', merchants, categories)).toBe('')
  })
})
