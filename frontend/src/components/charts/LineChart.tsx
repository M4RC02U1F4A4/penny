import { useId } from 'react'
import { area, curveLinear, line } from 'd3-shape'
import type { Point } from '../../api/types'
import { daysBetween } from '../../lib/dates'
import { formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'
import { niceStep } from './ticks'

/** The values the guide lines and the y axis sit on: round steps covering
 * lo–hi, at least three of them (issue #123). */
export function yTicks(lo: number, hi: number): number[] {
  const within = (step: number) => {
    const out: number[] = []
    for (let v = Math.ceil(lo / step) * step; v <= hi; v += step) out.push(v + 0)
    return out
  }
  const step = niceStep((hi - lo) / 3 || 1)
  const ticks = within(step)
  return ticks.length >= 3 ? ticks : within(step / 2)
}

/** The net worth line of frame 1: a green line over a soft area, guide
 * lines on round values labelled on the left, the last point marked. The
 * x labels are the caller's. */
export function LineChart({ points, height = 150, labels, color = 'var(--green)', areaColor, fill = true, marks, axis, glow = false, hideValues = false }: {
  points: Point[]
  height?: number
  labels: string[]
  /** Place points by date on this axis (a whole year drawn before it is
   * over); by default they fill the width. */
  axis?: { from: string; to: string }
  color?: string
  /** The colour of the soft area under the line; the line's by default. */
  areaColor?: string
  fill?: boolean
  /** Dates to mark with a dot (valuations). */
  marks?: string[]
  /** The «Profondità» line (issue #184, softened in #187): a faint glow
   * under it, a deeper area and the last point marked with a halo. */
  glow?: boolean
  /** Keep the values out of the label, as with the amounts hidden: the
   * net worth card while it is blurred (issue #197). */
  hideValues?: boolean
}) {
  const id = useId()
  const hidden = usePrivate() || hideValues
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
  const ticks = yTicks(lo, hi).map((t) => ({ t, label: formatCents(t, { cents: 'none' }) }))
  // The labels are placed absolutely: the gutter takes the width of the
  // longest (mono figures, about 6.5px each).
  const gutter = Math.max(28, ...ticks.map((k) => k.label.length * 6.5))
  return (
    <figure className="linechart">
      <div className="linechart-y" style={{ height, width: gutter }} aria-hidden>
        {ticks.map(({ t, label }) => (
          <span key={t} className="axis" style={{ top: y(t) }}>
            {label}
          </span>
        ))}
      </div>
      <div className="linechart-plot">
        <svg viewBox={`0 0 ${W} ${height}`} width="100%" height={height} preserveAspectRatio="none" role="img"
          aria-label={hidden ? undefined : `${formatCents(points[0]!.value)} → ${formatCents(last.value)}`}>
          <defs>
            <linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
              <stop offset="0" stopColor={areaColor ?? color} stopOpacity={glow ? '.32' : '.18'} />
              <stop offset="1" stopColor={areaColor ?? color} stopOpacity="0" />
            </linearGradient>
            {glow && (
              <filter id={`${id}-glow`} x="-5%" y="-50%" width="110%" height="200%">
                <feGaussianBlur stdDeviation="4" />
              </filter>
            )}
          </defs>
          <g stroke="var(--inset)">
            {ticks.map(({ t }) => (
              <path key={t} d={`M0 ${y(t)}H${W}`} vectorEffect="non-scaling-stroke" />
            ))}
          </g>
          {fill && <path d={area_} fill={`url(#${id})`} />}
          {glow && <path d={path} fill="none" stroke={areaColor ?? color} strokeWidth="5" opacity=".35" filter={`url(#${id}-glow)`} />}
          <path d={path} fill="none" stroke={color} strokeWidth={glow ? 2.25 : 2} strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
        </svg>
        {glow && <i className="linechart-end" style={{ left: `${(x(points.length - 1) / W) * 100}%`, top: y(last.value), background: color }} aria-hidden />}
        {marks && (
          <div className="linechart-marks" aria-hidden>
            {points.map((p, i) =>
              marks.includes(p.date) || (i % Math.max(1, Math.round(points.length / 8)) === 0 && marks.length > 0) ? (
                <i key={p.date} style={{ left: `${(x(i) / W) * 100}%`, top: y(p.value), background: color }} />
              ) : null,
            )}
          </div>
        )}
      </div>
      {/* Labels that all tell their year are too wide for a phone, which
          keeps the first, the middle and the last (issue #271). */}
      <div className={`linechart-x ${/\d{4}$/.test(labels[1] ?? '') ? 'years' : ''}`}>
        {labels.map((l, i) => (
          <span key={i}>{l}</span>
        ))}
      </div>
    </figure>
  )
}
