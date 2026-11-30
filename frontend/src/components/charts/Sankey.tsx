import { useId } from 'react'
import { sankey, sankeyLinkHorizontal, type SankeyGraph } from 'd3-sankey'
import type { SankeyLink, SankeyNode } from '../../api/types'
import { formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'

export interface DrawnNode extends SankeyNode {
  label: string
  color: string
}

type N = DrawnNode & { x0?: number; x1?: number; y0?: number; y1?: number }
type L = { source: string | N; target: string | N; value: number; width?: number }

/** Lays out the API's nodes and links with d3-sankey and draws them: the
 * server decided every value, this only places them. Frame 5b: wide rounded
 * nodes, links shaded from the source's colour to the target's, and labels
 * on two lines (name; amount in mono figures) beside each node. */
export function Sankey({ nodes, links, width = 1060, height = 560, compact = false }: { nodes: DrawnNode[]; links: SankeyLink[]; width?: number; height?: number; compact?: boolean }) {
  const hidden = usePrivate()
  const uid = useId().replace(/:/g, '')
  if (nodes.length === 0) return null
  const layout = sankey<N, L>()
    .nodeId((n) => n.id)
    .nodeWidth(compact ? 12 : 16)
    .nodePadding(compact ? 22 : 28)
    .nodeAlign((n) => (n as N).column - 1)
    .nodeSort(null)
    .extent([
      [compact ? 12 : 150, 16],
      [width - (compact ? 150 : 150), height - 16],
    ])
  const graph: SankeyGraph<N, L> = layout({ nodes: nodes.map((n) => ({ ...n })), links: links.map((l) => ({ ...l })) })
  // The colour a link starts from and ends with: into the income total it
  // keeps its source's colour all the way.
  const ends = (l: L) => {
    const s = l.source as N
    const t = l.target as N
    return [s.color, t.kind === 'income_total' ? s.color : t.color] as const
  }
  return (
    <svg viewBox={`0 0 ${width} ${height}`} width="100%" className="sankey" role="img">
      <defs>
        {graph.links.map((l, i) => {
          const [from, to] = ends(l)
          return from === to ? null : (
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
          const [from, to] = ends(l)
          return (
            <path key={i} d={sankeyLinkHorizontal()(l as never) ?? ''} stroke={from === to ? from : `url(#${uid}-${i})`}
              strokeWidth={Math.max(1, l.width ?? 1)} className="sankey-link">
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
        // Labels go right wherever nothing flows out of the node (the last
        // column, a group without subcategories) and of the income total;
        // left of nodes that flow on (on the phone: always right).
        const right = compact || n.column === 2 || (n.sourceLinks?.length ?? 0) === 0
        const x = right ? x1 + 10 : x0 - 10
        return (
          <g key={n.id}>
            <rect x={x0} y={y0} width={x1 - x0} height={h} rx={Math.min(5, h / 2)} fill={n.color} />
            <text x={x} y={mid - 3} textAnchor={right ? 'start' : 'end'} className="sankey-label">
              {n.label}
            </text>
            <text x={x} y={mid + 14} textAnchor={right ? 'start' : 'end'} className="sankey-value">
              {formatCents(n.value, { currency: true })}
            </text>
          </g>
        )
      })}
    </svg>
  )
}
