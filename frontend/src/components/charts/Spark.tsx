import { useId } from 'react'
import { sparkPoints } from '../../lib/overview'

/** Small charts of the overview's tiles and rows (issue #184). They carry
 * no figures, so hiding the amounts leaves them as they are. */

/** A small line over a soft area, its last point marked. */
export function SparkLine({ values, color, width = 96, height = 28, area = true }: { values: number[]; color: string; width?: number; height?: number; area?: boolean }) {
  const id = useId()
  const pts = sparkPoints(values, width, height - 4).map(([x, y]) => [x, y + 2] as const)
  if (pts.length < 2) return <svg width={width} height={height} aria-hidden />
  const d = pts.map(([x, y], i) => `${i ? 'L' : 'M'}${x.toFixed(1)},${y.toFixed(1)}`).join(' ')
  const [lx, ly] = pts[pts.length - 1]!
  return (
    <svg className="spark" width={width} height={height} viewBox={`-3 0 ${width + 6} ${height}`} aria-hidden>
      {area && (
        <>
          <defs>
            <linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
              <stop offset="0" stopColor={color} stopOpacity=".22" />
              <stop offset="1" stopColor={color} stopOpacity="0" />
            </linearGradient>
          </defs>
          <path d={`${d} L${width},${height} L0,${height} Z`} fill={`url(#${id})`} />
        </>
      )}
      <path d={d} fill="none" stroke={color} strokeWidth="1.8" strokeLinejoin="round" strokeLinecap="round" />
      <circle cx={lx} cy={ly} r="2.5" fill={color} />
    </svg>
  )
}

/** Small bars, the last one full and the others faded. */
export function SparkBars({ values, color, width = 96, height = 40 }: { values: number[]; color: string; width?: number; height?: number }) {
  const n = values.length
  if (n === 0) return <svg width={width} height={height} aria-hidden />
  const max = Math.max(...values, 0)
  const gap = 5
  const bw = (width - gap * (n - 1)) / n
  return (
    <svg className="spark" width={width} height={height} aria-hidden>
      {values.map((v, i) => {
        const h = max > 0 ? Math.max(3, (Math.max(v, 0) / max) * height) : 3
        return <rect key={i} x={i * (bw + gap)} y={height - h} width={bw} height={h} rx="3" fill={color} opacity={i === n - 1 ? 1 : 0.35} />
      })}
    </svg>
  )
}

/** A ring filled to a share in basis points (0–10000), the percent in the
 * middle. */
export function Ring({ bp, size = 52, label }: { bp: number | null; size?: number; label: string }) {
  const id = useId()
  const r = 21
  const c = 2 * Math.PI * r
  const share = Math.min(Math.max(bp ?? 0, 0), 10000) / 10000
  return (
    <svg className="ring" width={size} height={size} viewBox="0 0 52 52" aria-hidden>
      <defs>
        <linearGradient id={id}>
          <stop offset="0" stopColor="var(--lav)" />
          <stop offset="1" stopColor="var(--violet)" />
        </linearGradient>
      </defs>
      <circle cx="26" cy="26" r={r} fill="none" stroke="rgba(255,255,255,.1)" strokeWidth="6" />
      {share > 0 && (
        <circle cx="26" cy="26" r={r} fill="none" stroke={`url(#${id})`} strokeWidth="6" strokeLinecap="round" strokeDasharray={`${share * c} ${c}`} transform="rotate(-90 26 26)" />
      )}
      <text x="26" y="30" textAnchor="middle" fontSize="11.5" fontWeight="700" fill="currentColor">
        {label}
      </text>
    </svg>
  )
}
