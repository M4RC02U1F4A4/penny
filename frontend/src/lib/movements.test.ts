import { describe, expect, it } from 'vitest'
import { ui } from '../i18n'
import { movementName } from './movements'

describe('movementName', () => {
  it('is the merchant, else the description, else the fallback', () => {
    expect(movementName({ merchant_name: 'Supermercato', description: 'Spesa' })).toBe('Supermercato')
    expect(movementName({ merchant_name: null, description: 'Spesa' })).toBe('Spesa')
    expect(movementName({ merchant_name: '', description: '' })).toBe(ui.tx.uncategorised)
    expect(movementName({ merchant_name: null, description: '' }, ui.tx.split)).toBe(ui.tx.split)
  })
})
