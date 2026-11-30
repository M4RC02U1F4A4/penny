import { useId } from 'react'
import { area, curveLinear, line } from 'd3-shape'
import type { Point } from '../../api/types'
import { formatCents } from '../../lib/money'

/** The net worth line of frame 1: a green line over a soft area, three
 * guide lines, the last point marked. Labels are the caller's. */
export function LineChart({ points, height = 150, labels }: { points: Point[]; height?: number; labels: string[] }) {
  const id = useId()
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
  const x = (i: number) => (points.length === 1 ? W : (i / (points.length - 1)) * W)
  const y = (v: number) => 12 + (1 - (v - lo) / (hi - lo)) * (height - 24)
  const path = line<Point>().x((_, i) => x(i)).y((p) => y(p.value)).curve(curveLinear)(points) ?? ''
  const fill = area<Point>().x((_, i) => x(i)).y0(height).y1((p) => y(p.value)).curve(curveLinear)(points) ?? ''
  const last = points[points.length - 1]!
  return (
    <figure className="linechart">
      <svg viewBox={`0 0 ${W} ${height}`} width="100%" height={height} preserveAspectRatio="none" role="img"
        aria-label={`${formatCents(points[0]!.value)} → ${formatCents(last.value)}`}>
        <defs>
          <linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
            <stop offset="0" stopColor="var(--green)" stopOpacity=".18" />
            <stop offset="1" stopColor="var(--green)" stopOpacity="0" />
          </linearGradient>
        </defs>
        <g stroke="var(--inset)">
          {[0.2, 0.5, 0.8].map((f) => (
            <path key={f} d={`M0 ${height * f}H${W}`} vectorEffect="non-scaling-stroke" />
          ))}
        </g>
        <path d={fill} fill={`url(#${id})`} />
        <path d={path} fill="none" stroke="var(--green)" strokeWidth="2" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
      </svg>
      <div className="linechart-x">
        {labels.map((l, i) => (
          <span key={i}>{l}</span>
        ))}
      </div>
    </figure>
  )
}
