import { afterEach, describe, expect, it, vi } from 'vitest'
import { makeGate } from './updateGate'

let hidden = false
Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => (hidden ? 'hidden' : 'visible') })

afterEach(() => {
  hidden = false
  document.body.innerHTML = ''
})

function setup() {
  let t = 1_000_000
  const gate = makeGate(() => t)
  const run = vi.fn()
  return { gate, run, advance: (ms: number) => (t += ms) }
}

describe('update gate', () => {
  it('runs at once right after a load, before the first touch', () => {
    const { gate, run } = setup()
    gate.whenSafe(run)
    expect(run).toHaveBeenCalledOnce()
  })

  it('waits while someone is using the page, runs when it is hidden', () => {
    const { gate, run, advance } = setup()
    gate.input()
    advance(10_000)
    gate.whenSafe(run)
    expect(run).not.toHaveBeenCalled()
    hidden = true
    gate.tryRun()
    expect(run).toHaveBeenCalledOnce()
  })

  it('runs once the page has been idle for a while', () => {
    const { gate, run, advance } = setup()
    gate.input()
    gate.whenSafe(run)
    advance(60_000)
    gate.tryRun()
    expect(run).not.toHaveBeenCalled()
    advance(60_000)
    gate.tryRun()
    expect(run).toHaveBeenCalledOnce()
  })

  // The last one: a statement check with ticks (issue #263).
  it('never runs while a dialog or the side panel is open, or a page holds something not saved', () => {
    for (const html of ['<div role="dialog"></div>', '<div role="alertdialog"></div>', '<section class="panel"></section>', '<div class="spot" data-unsaved></div>']) {
      const { gate, run } = setup()
      document.body.innerHTML = html
      hidden = true
      gate.whenSafe(run)
      expect(run).not.toHaveBeenCalled()
      document.body.innerHTML = ''
      gate.tryRun()
      expect(run).toHaveBeenCalledOnce()
    }
  })

  it('runs the action once', () => {
    const { gate, run } = setup()
    gate.whenSafe(run)
    gate.tryRun()
    expect(run).toHaveBeenCalledOnce()
  })
})
