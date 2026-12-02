import { useEffect, useRef, useState, type PointerEvent } from 'react'
import { ImageIcon } from 'lucide-react'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError, api } from '../api/client'
import { Modal } from '../components/Modal'
import { errorText, ui } from '../i18n'
import { clampOffset, cropToBase64 } from '../lib/avatar'

/** The circle's width in the stage, in CSS pixels. */
const D = 220
const STAGE = 280

/** Centring a new profile picture (canvas frame 59, issue #183): drag it,
 * zoom it, and what the circle covers is sent as a 256 px square. */
export function AvatarDialog({ file, onClose }: { file: File; onClose: () => void }) {
  const qc = useQueryClient()
  // Read as a data: URL: the page's policy allows data: images, not blob:.
  const [url, setUrl] = useState<string | null>(null)
  const img = useRef<HTMLImageElement>(null)
  const [dims, setDims] = useState<{ w: number; h: number } | null>(null)
  const [zoom, setZoom] = useState(1)
  const [off, setOff] = useState({ dx: 0, dy: 0 })
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const drag = useRef<{ x: number; y: number; dx: number; dy: number } | null>(null)
  useEffect(() => {
    const reader = new FileReader()
    reader.onload = () => setUrl(typeof reader.result === 'string' ? reader.result : null)
    reader.onerror = () => setError(ui.settings.avatarBad)
    reader.readAsDataURL(file)
    return () => reader.abort()
  }, [file])

  const place = (z: number, dx: number, dy: number) => {
    if (!dims) return
    setZoom(z)
    setOff(clampOffset(dims.w, dims.h, z, dx, dy, D))
  }
  const down = (e: PointerEvent) => {
    e.currentTarget.setPointerCapture(e.pointerId)
    drag.current = { x: e.clientX, y: e.clientY, ...off }
  }
  const move = (e: PointerEvent) => {
    const d = drag.current
    if (d) place(zoom, d.dx + e.clientX - d.x, d.dy + e.clientY - d.y)
  }
  const save = async () => {
    if (!img.current) return
    setBusy(true)
    setError(null)
    try {
      const image = await cropToBase64(img.current, zoom, off.dx, off.dy, D)
      await api('PUT', '/me/avatar', { image })
      await qc.invalidateQueries({ queryKey: ['me'] })
      onClose()
    } catch (x) {
      setError(errorText(x instanceof ApiError ? x.code : undefined))
      setBusy(false)
    }
  }

  const s = dims ? (D / Math.min(dims.w, dims.h)) * zoom : 1
  return (
    <Modal
      title={ui.settings.avatarTitle}
      icon={<ImageIcon />}
      onClose={onClose}
      width={380}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>
            {ui.actions.cancel}
          </button>
          <button type="button" className="btn dark" disabled={!dims || busy} onClick={() => void save()}>
            {ui.settings.avatarUse}
          </button>
        </>
      }
    >
      <p className="muted small">{ui.settings.avatarHelp}</p>
      <div className="av-stage" style={{ width: STAGE, height: STAGE }} onPointerDown={down} onPointerMove={move} onPointerUp={() => (drag.current = null)}>
        {url && <img
          ref={img}
          src={url}
          alt=""
          draggable={false}
          onLoad={(e) => setDims({ w: e.currentTarget.naturalWidth, h: e.currentTarget.naturalHeight })}
          onError={() => setError(ui.settings.avatarBad)}
          style={dims ? { width: dims.w * s, height: dims.h * s, left: (STAGE - dims.w * s) / 2 + off.dx, top: (STAGE - dims.h * s) / 2 + off.dy } : { opacity: 0 }}
        />}
        <span className="av-mask" style={{ ['--d' as string]: `${D / 2}px` }} />
      </div>
      <label className="av-zoom">
        <span aria-hidden>−</span>
        <input type="range" min={1} max={3} step={0.01} value={zoom} aria-label={ui.settings.avatarZoom} onChange={(e) => place(Number(e.target.value), off.dx, off.dy)} />
        <span aria-hidden>+</span>
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  )
}
