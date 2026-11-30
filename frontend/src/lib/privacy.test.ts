import { afterEach, describe, expect, it } from 'vitest'
import { applyPrivate, loadPrivate, savePrivate } from './privacy'

afterEach(() => savePrivate(false))

describe('privacy', () => {
  it('remembers the choice and marks the document', () => {
    expect(loadPrivate()).toBe(false)
    savePrivate(true)
    expect(loadPrivate()).toBe(true)
    expect(document.documentElement.classList.contains('private')).toBe(true)
    applyPrivate(false)
    expect(document.documentElement.classList.contains('private')).toBe(false)
  })
})
