// The crop of a profile picture (issue #183): the photo is shown with its
// short side filling a circle d px wide, times zoom, moved by (dx, dy)
// display pixels; what the circle covers becomes a 256 px square.

export const AVATAR_SIZE = 256

const scaleOf = (w: number, h: number, zoom: number, d: number) => (d / Math.min(w, h)) * zoom

/** The drag kept inside the photo, so the circle never shows its edge. */
export function clampOffset(w: number, h: number, zoom: number, dx: number, dy: number, d: number): { dx: number; dy: number } {
  const s = scaleOf(w, h, zoom, d)
  const mx = (w * s - d) / 2
  const my = (h * s - d) / 2
  return { dx: Math.max(-mx, Math.min(mx, dx)) + 0, dy: Math.max(-my, Math.min(my, dy)) + 0 }
}

/** The square of the photo, in its own pixels, that the circle covers. */
export function cropRect(w: number, h: number, zoom: number, dx: number, dy: number, d: number): { sx: number; sy: number; size: number } {
  const s = scaleOf(w, h, zoom, d)
  const size = d / s
  const cx = w / 2 - dx / s
  const cy = h / 2 - dy / s
  return { sx: Math.round(cx - size / 2), sy: Math.round(cy - size / 2), size: Math.round(size) }
}

/** Draws the crop as a 256 px square and returns it as base64 (WebP where
 * the browser makes it, JPEG otherwise), ready for PUT /me/avatar. */
export async function cropToBase64(img: HTMLImageElement, zoom: number, dx: number, dy: number, d: number): Promise<string> {
  const { sx, sy, size } = cropRect(img.naturalWidth, img.naturalHeight, zoom, dx, dy, d)
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = AVATAR_SIZE
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('no canvas')
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, sx, sy, size, size, 0, 0, AVATAR_SIZE, AVATAR_SIZE)
  let url = canvas.toDataURL('image/webp', 0.86)
  if (!url.startsWith('data:image/webp')) url = canvas.toDataURL('image/jpeg', 0.88)
  return url.slice(url.indexOf(',') + 1)
}
