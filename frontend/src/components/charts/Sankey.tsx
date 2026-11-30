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
 * server decided every value, this only places them. */
export function Sankey({ nodes, links, width = 1060, height = 560, compact = false }: { nodes: DrawnNode[]; links: SankeyLink[]; width?: number; height?: number; compact?: boolean }) {
  const hidden = usePrivate()
  if (nodes.length === 0) return null
  const layout = sankey<N, L>()
    .nodeId((n) => n.id)
    .nodeWidth(10)
    .nodePadding(14)
    .nodeAlign((n) => (n as N).column - 1)
    .nodeSort(null)
    // Room above for the income total's label, drawn over its node.
    .extent([
      [compact ? 40 : 150, 28],
      [width - (compact ? 190 : 130), height - 10],
    ])
  const graph: SankeyGraph<N, L> = layout({ nodes: nodes.map((n) => ({ ...n })), links: links.map((l) => ({ ...l })) })
  return (
    <svg viewBox={`0 0 ${width} ${height}`} width="100%" className="sankey" role="img">
      <g fill="none">
        {graph.links.map((l, i) => {
          const t = l.target as N
          const s = l.source as N
          return (
            <path key={i} d={sankeyLinkHorizontal()(l as never) ?? ''} stroke={t.kind === 'income_total' ? s.color : t.color}
              strokeOpacity={0.22} strokeWidth={Math.max(1, l.width ?? 1)} className="sankey-link">
              <title>{hidden ? `${s.label} → ${t.label}` : `${s.label} → ${t.label}: ${formatCents(l.value)}`}</title>
            </path>
          )
        })}
      </g>
      {graph.nodes.map((n) => {
        const x0 = n.x0 ?? 0
        const x1 = n.x1 ?? 0
        const y0 = n.y0 ?? 0
        const y1 = n.y1 ?? 0
        const mid = (y0 + y1) / 2
        const right = compact ? n.column === 2 : n.column === 4
        const top = compact ? n.column === 1 : n.column === 2
        return (
          <g key={n.id}>
            <rect x={x0} y={y0} width={x1 - x0} height={Math.max(1, y1 - y0)} rx={2} fill={n.color} />
            {top ? (
              <text x={(x0 + x1) / 2} y={y0 - 8} textAnchor="middle" className="sankey-label">
                <tspan className="strong">{n.label}</tspan> <tspan className="sankey-value">{formatCents(n.value)}</tspan>
              </text>
            ) : (
              <text x={right ? x1 + 8 : x0 - 8} y={mid} textAnchor={right ? 'start' : 'end'} className="sankey-label">
                <tspan className="strong" x={right ? x1 + 8 : x0 - 8} dy={right ? 4 : -2}>{n.label}</tspan>
                {right ? (
                  <tspan className="sankey-value"> {formatCents(n.value)}</tspan>
                ) : (
                  <tspan className="sankey-value" x={x0 - 8} dy={14}>
                    {formatCents(n.value)}
                  </tspan>
                )}
              </text>
            )}
          </g>
        )
      })}
    </svg>
  )
}
