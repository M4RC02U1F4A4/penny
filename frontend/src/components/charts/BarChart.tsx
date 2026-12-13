import { formatCents } from '../../lib/money'
import { niceStep, stepTicks } from './ticks'

export interface Bar {
  label: string
  sub?: string
  value: number
  /** The year still running: drawn lighter with a dashed edge. */
  partial?: boolean
}

/** Yearly gains (frame 3): bars from zero, the value above each one. */
export function BarChart({ bars, height = 220 }: { bars: Bar[]; height?: number }) {
  const W = 360
  const top = 24
  const bottom = 40
  const plotH = height - top - bottom
  const values = bars.map((b) => b.value)
  const hi = Math.max(0, ...values)
  const lo = Math.min(0, ...values)
  const step = niceStep((hi - lo) / 3 || 1)
  // At least one step above zero, even when every year lost.
  const { min, max, ticks } = stepTicks(lo, Math.max(hi, step), step, 1)
  const y = (v: number) => top + ((max - v) / (max - min)) * plotH
  const tick = (v: number) => formatCents(v, { cents: 'ifAny' })
  // Room for the longest tick label, in the 11px mono of .axis (about 7
  // units a character): a fixed margin cut "15.000" to ".000" (issue #132).
  const left = Math.max(36, 12 + 7 * Math.max(...ticks.map((t) => tick(t).length)))
  const slot = (W - left) / Math.max(bars.length, 1)
  const bw = Math.min(54, slot * 0.55)
  return (
    <svg viewBox={`0 0 ${W} ${height}`} width="100%" height={height} className="barchart" role="img">
      {ticks.map((t) => (
        <g key={t}>
          <line x1={left} x2={W} y1={y(t)} y2={y(t)} stroke="var(--inset)" />
          <text x={left - 8} y={y(t) + 4} textAnchor="end" className="axis">
            {tick(t)}
          </text>
        </g>
      ))}
      {bars.map((b, i) => {
        const x = left + slot * i + (slot - bw) / 2
        const y0 = y(Math.max(0, b.value))
        const h = Math.abs(y(b.value) - y(0))
        const fill = b.value < 0 ? 'var(--red)' : 'var(--green)'
        return (
          <g key={b.label}>
            <rect x={x} y={y0} width={bw} height={Math.max(h, 1)} rx={4} fill={fill} opacity={b.partial ? 0.75 : i === bars.length - 1 ? 1 : 0.55}
              strokeDasharray={b.partial ? '4 3' : undefined} stroke={b.partial ? fill : undefined} />
            <text x={x + bw / 2} y={y0 - 8} textAnchor="middle" className="bar-value">
              {formatCents(b.value, { sign: true, cents: 'none' })}
            </text>
            <text x={x + bw / 2} y={height - bottom + 18} textAnchor="middle" className="bar-label">
              {b.label}
            </text>
            {b.sub && (
              <text x={x + bw / 2} y={height - bottom + 32} textAnchor="middle" className="bar-sub">
                {b.sub}
              </text>
            )}
          </g>
        )
      })}
    </svg>
  )
}
