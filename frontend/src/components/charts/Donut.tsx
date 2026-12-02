import type { ReactNode } from 'react'

export interface Slice {
  key: string
  value: number
  color: string
}

/** A ring of slices (issue #128): each slice an arc as long as its share,
 * with a small gap between them; the middle holds the caller's content. */
export function Donut({ slices, size = 220, children }: { slices: Slice[]; size?: number; children?: ReactNode }) {
  const total = slices.reduce((s, x) => s + x.value, 0)
  const gap = slices.length > 1 ? 1.6 : 0
  let start = 0
  return (
    <div className="donut" style={{ width: size, height: size }}>
      <svg viewBox="0 0 160 160" width={size} height={size} role="img" aria-hidden>
        <circle cx="80" cy="80" r="64" fill="none" stroke="var(--inset)" strokeWidth="18" />
        {total > 0 &&
          slices.map((s) => {
            const share = (s.value / total) * 100
            const len = Math.max(share - gap, 0.3)
            const el = (
              <circle key={s.key} cx="80" cy="80" r="64" pathLength={100} fill="none" stroke={s.color} strokeWidth="18"
                strokeDasharray={`${len} ${100 - len}`} strokeDashoffset={-(start + gap / 2)} transform="rotate(-90 80 80)" />
            )
            start += share
            return el
          })}
      </svg>
      {children && <div className="donut-in">{children}</div>}
    </div>
  )
}
