import { describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import { formErrorText } from './index'

describe('formErrorText', () => {
  const slots = ['amount', 'date']
  it('leaves field errors to their fields', () => {
    expect(formErrorText(new ApiError(422, 'validation_failed', '', [{ field: 'date', code: 'invalid' }]), slots)).toBeNull()
  })
  it('says something when a field has no place on the form', () => {
    expect(formErrorText(new ApiError(422, 'validation_failed', '', [{ field: 'merchant_id', code: 'invalid' }]), slots)).toBe('Alcuni campi non vanno bene.')
  })
  it('shows any other error', () => {
    expect(formErrorText(new ApiError(409, 'name_taken', ''), slots)).toBe('Esiste già un elemento con questo nome.')
    expect(formErrorText(null, slots)).toBeNull()
  })
})
