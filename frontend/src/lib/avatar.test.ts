import { describe, expect, it } from 'vitest'
import { clampOffset, cropRect } from './avatar'

// A 1200×800 photo shown in a circle 256 px wide (issue #183).
const D = 256

describe('the crop of a profile picture', () => {
  it('takes the middle square of the short side at zoom 1', () => {
    expect(cropRect(1200, 800, 1, 0, 0, D)).toEqual({ sx: 200, sy: 0, size: 800 })
  })
  it('takes a smaller square when zoomed', () => {
    expect(cropRect(1200, 800, 2, 0, 0, D)).toEqual({ sx: 400, sy: 200, size: 400 })
  })
  it('follows a drag: the image moved right shows more of its left', () => {
    // At zoom 1 the photo is shown 384×256: 64 px of slack on each side.
    expect(cropRect(1200, 800, 1, 64, 0, D)).toEqual({ sx: 0, sy: 0, size: 800 })
  })
  it('never lets the circle leave the photo', () => {
    expect(clampOffset(1200, 800, 1, 500, 40, D)).toEqual({ dx: 64, dy: 0 })
    expect(clampOffset(1200, 800, 2, -500, 500, D)).toEqual({ dx: -256, dy: 128 })
  })
})
