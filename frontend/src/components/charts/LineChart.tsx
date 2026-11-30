import { useId } from 'react'
import { area, curveLinear, line } from 'd3-shape'
import type { Point } from '../../api/types'
import { daysBetween } from '../../lib/dates'
import { formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'

/** The net worth line of frame 1: a green line over a soft area, three
 * guide lines, the last point marked. Labels are the caller's. */
export function LineChart({ points, height = 150, labels, color = 'var(--green)', fill = true, marks, axis }: {
  points: Point[]
  height?: number
  labels: string[]
  /** Place points by date on this axis (a whole year drawn before it is
   * over); by default they fill the width. */
  axis?: { from: string; to: string }
  color?: string
  fill?: boolean
  /** Dates to mark with a dot (valuations). */
  marks?: string[]
}) {
  const id = useId()
  const hidden = usePrivate()
  const W = 700
  if (points.length === 0) return <div style={{ height }} />
  const values = points.map((p) => p.value)
  let lo = Math.min(...values)
  let hi = Math.max(...values)
  if (lo === hi) {
    lo -= 1
    hi += 1
  }
  const pad = (hi - lo) * 0.15
  lo -= pad
  hi += pad
  const span = axis ? Math.max(1, daysBetween(axis.from, axis.to)) : 0
  const x = (i: number) =>
    axis ? (daysBetween(axis.from, points[i]!.date) / span) * W : points.length === 1 ? W : (i / (points.length - 1)) * W
  const y = (v: number) => 12 + (1 - (v - lo) / (hi - lo)) * (height - 24)
  const path = line<Point>().x((_, i) => x(i)).y((p) => y(p.value)).curve(curveLinear)(points) ?? ''
  const area_ = area<Point>().x((_, i) => x(i)).y0(height).y1((p) => y(p.value)).curve(curveLinear)(points) ?? ''
  const last = points[points.length - 1]!
  return (
    <figure className="linechart">
      <svg viewBox={`0 0 ${W} ${height}`} width="100%" height={height} preserveAspectRatio="none" role="img"
        aria-label={hidden ? undefined : `${formatCents(points[0]!.value)} → ${formatCents(last.value)}`}>
        <defs>
          <linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
            <stop offset="0" stopColor={color} stopOpacity=".18" />
            <stop offset="1" stopColor={color} stopOpacity="0" />
          </linearGradient>
        </defs>
        <g stroke="var(--inset)">
          {[0.2, 0.5, 0.8].map((f) => (
            <path key={f} d={`M0 ${height * f}H${W}`} vectorEffect="non-scaling-stroke" />
          ))}
        </g>
        {fill && <path d={area_} fill={`url(#${id})`} />}
        <path d={path} fill="none" stroke={color} strokeWidth="2" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
      </svg>
      {marks && (
        <div className="linechart-marks" aria-hidden>
          {points.map((p, i) =>
            marks.includes(p.date) || (i % Math.max(1, Math.round(points.length / 8)) === 0 && marks.length > 0) ? (
              <i key={p.date} style={{ left: `${(x(i) / W) * 100}%`, top: y(p.value), background: color }} />
            ) : null,
          )}
        </div>
      )}
      <div className="linechart-x">
        {labels.map((l, i) => (
          <span key={i}>{l}</span>
        ))}
      </div>
    </figure>
  )
}
