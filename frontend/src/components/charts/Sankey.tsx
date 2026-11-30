import { useId, useState } from 'react'
import { sankey, sankeyLinkHorizontal, type SankeyGraph } from 'd3-sankey'
import type { SankeyLink, SankeyNode } from '../../api/types'
import { formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'

export interface DrawnNode extends SankeyNode {
  label: string
  color: string
}

type N = DrawnNode & { x0?: number; x1?: number; y0?: number; y1?: number; sourceLinks?: unknown[] }
type L = { source: string | N; target: string | N; value: number; width?: number }

/** The vertical room a two-line label needs. */
const LABEL_ROOM = 36

/** The gap between nodes of a column: the preferred one, unless the column
 * with the most nodes would spend more than 40% of the height on gaps. */
export function nodePadding(nodes: { column: number }[], height: number, preferred: number): number {
  const perColumn = new Map<number, number>()
  for (const n of nodes) perColumn.set(n.column, (perColumn.get(n.column) ?? 0) + 1)
  const most = Math.max(1, ...perColumn.values())
  if (most < 2) return preferred
  return Math.max(6, Math.min(preferred, Math.floor((height * 0.4) / (most - 1))))
}

/** The labels to show: in each column and on each side, the bigger nodes
 * first, a label only where it does not crowd one already placed. The
 * others show passing over their node (issue #115). */
export function visibleLabels(nodes: { id: string; column: number; right: boolean; value: number; mid: number }[]): Set<string> {
  const shown = new Set<string>()
  const placed = new Map<string, number[]>()
  for (const n of [...nodes].sort((a, b) => b.value - a.value)) {
    const lane = `${n.column}:${n.right}`
    const mids = placed.get(lane) ?? []
    if (mids.every((m) => Math.abs(m - n.mid) >= LABEL_ROOM)) {
      shown.add(n.id)
      placed.set(lane, [...mids, n.mid])
    }
  }
  return shown
}

/** Lays out the API's nodes and links with d3-sankey and draws them: the
 * server decided every value, this only places them (issue #115). Light
 * links shaded from the source's colour to the target's; wide rounded
 * nodes; labels on two lines (name; amount in mono figures) beside each
 * node, without a halo, hidden where they would crowd and shown passing
 * over the node, which also brings its links forward. */
export function Sankey({ nodes, links, width = 1060, height = 560, compact = false }: { nodes: DrawnNode[]; links: SankeyLink[]; width?: number; height?: number; compact?: boolean }) {
  const hidden = usePrivate()
  const uid = useId().replace(/:/g, '')
  const [hover, setHover] = useState<string | null>(null)
  if (nodes.length === 0) return null
  const layout = sankey<N, L>()
    .nodeId((n) => n.id)
    .nodeWidth(compact ? 12 : 18)
    .nodePadding(nodePadding(nodes, height, compact ? 20 : 26))
    .nodeAlign((n) => (n as N).column - 1)
    .nodeSort(null)
    .extent([
      [compact ? 12 : 150, 12],
      [width - 150, height - 12],
    ])
  const graph: SankeyGraph<N, L> = layout({ nodes: nodes.map((n) => ({ ...n })), links: links.map((l) => ({ ...l })) })
  // The colour a link starts from and ends with: into the income total it
  // keeps its source's colour all the way.
  const ends = (l: L) => {
    const s = l.source as N
    const t = l.target as N
    return [s.color, t.kind === 'income_total' ? s.color : t.color] as const
  }
  // Labels go right wherever nothing flows out of the node (the last
  // column, a group without subcategories) and of the income total; left
  // of nodes that flow on (on the phone: always right).
  const right = (n: N) => compact || n.column === 2 || (n.sourceLinks?.length ?? 0) === 0
  const shown = visibleLabels(
    graph.nodes.map((n) => ({ id: n.id, column: n.column, right: right(n), value: n.value, mid: ((n.y0 ?? 0) + (n.y1 ?? 0)) / 2 })),
  )
  const touches = (l: L) => hover !== null && ((l.source as N).id === hover || (l.target as N).id === hover)
  return (
    <svg viewBox={`0 0 ${width} ${height}`} width="100%" className={`sankey ${hover ? 'focus' : ''}`} role="img">
      <defs>
        {graph.links.map((l, i) => {
          const [from, to] = ends(l)
          return (
            <linearGradient key={i} id={`${uid}-${i}`} gradientUnits="userSpaceOnUse" x1={(l.source as N).x1} x2={(l.target as N).x0}>
              <stop offset="0" stopColor={from} />
              <stop offset="1" stopColor={to} />
            </linearGradient>
          )
        })}
      </defs>
      <g fill="none">
        {graph.links.map((l, i) => {
          const t = l.target as N
          const s = l.source as N
          return (
            <path key={i} d={sankeyLinkHorizontal()(l as never) ?? ''} stroke={`url(#${uid}-${i})`}
              strokeWidth={Math.max(1, l.width ?? 1)} className={`sankey-link ${touches(l) ? 'on' : ''}`}>
              <title>{hidden ? `${s.label} → ${t.label}` : `${s.label} → ${t.label}: ${formatCents(l.value, { currency: true })}`}</title>
            </path>
          )
        })}
      </g>
      {graph.nodes.map((n) => {
        const x0 = n.x0 ?? 0
        const x1 = n.x1 ?? 0
        const y0 = n.y0 ?? 0
        const y1 = n.y1 ?? 0
        const h = Math.max(2, y1 - y0)
        const mid = (y0 + y1) / 2
        const r = right(n)
        const x = r ? x1 + 10 : x0 - 10
        return (
          <g key={n.id} className={`sankey-node ${shown.has(n.id) ? '' : 'quiet'} ${hover === n.id ? 'on' : ''}`}
            onMouseEnter={() => setHover(n.id)} onMouseLeave={() => setHover(null)}>
            <rect x={x0} y={y0} width={x1 - x0} height={h} rx={Math.min(compact ? 4 : 6, h / 2)} fill={n.color} />
            <rect x={x0 - 6} y={y0 - 4} width={x1 - x0 + 12} height={h + 8} fill="transparent" />
            <text x={x} y={mid - 3} textAnchor={r ? 'start' : 'end'} className="sankey-label">
              {n.label}
            </text>
            <text x={x} y={mid + 14} textAnchor={r ? 'start' : 'end'} className="sankey-value">
              {formatCents(n.value, { currency: true })}
            </text>
            <title>{hidden ? n.label : `${n.label}: ${formatCents(n.value, { currency: true })}`}</title>
          </g>
        )
      })}
    </svg>
  )
}
