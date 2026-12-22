import { useId, useLayoutEffect, useRef, useState } from 'react'
import { sankey, sankeyLinkHorizontal, type SankeyGraph } from 'd3-sankey'
import type { SankeyLink, SankeyNode } from '../../api/types'
import { formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'

export interface DrawnNode extends SankeyNode {
  label: string
  color: string
}

type N = DrawnNode & { x0?: number; x1?: number; y0?: number; y1?: number; sourceLinks?: unknown[]; targetLinks?: unknown[] }
type L = { source: string | N; target: string | N; value: number; width?: number }

/** A name cut to max characters, but never to a stump. */
export function cut(name: string, max: number): string {
  const n = Math.max(8, max)
  return name.length <= n ? name : `${name.slice(0, n - 1).trimEnd()}…`
}

/** The vertical room a two-line label needs, in the chart's units (the
 * phone's chart is drawn smaller, so its labels need a little more). */
const LABEL_ROOM = 32
const LABEL_ROOM_COMPACT = 40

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
export function visibleLabels(nodes: { id: string; column: number; right: boolean; value: number; mid: number }[], room = LABEL_ROOM): Set<string> {
  const shown = new Set<string>()
  const placed = new Map<string, number[]>()
  for (const n of [...nodes].sort((a, b) => b.value - a.value)) {
    const lane = `${n.column}:${n.right}`
    const mids = placed.get(lane) ?? []
    if (mids.every((m) => Math.abs(m - n.mid) >= room)) {
      shown.add(n.id)
      placed.set(lane, [...mids, n.mid])
    }
  }
  return shown
}

/** The outline of a node: rounded on its free sides only (the left of a
 * node nothing flows into, the right of one nothing flows out of), square
 * where links join it; a thin node is a plain rectangle. */
export function nodePath(x0: number, y0: number, x1: number, y1: number, roundLeft: boolean, roundRight: boolean, radius: number): string {
  const r = Math.max(0, Math.min(radius, (y1 - y0) / 2, (x1 - x0) / 2))
  const l = roundLeft ? r : 0
  const rr = roundRight ? r : 0
  return [
    `M${x0 + l},${y0}`,
    `H${x1 - rr}`,
    rr ? `Q${x1},${y0} ${x1},${y0 + rr}` : '',
    `V${y1 - rr}`,
    rr ? `Q${x1},${y1} ${x1 - rr},${y1}` : '',
    `H${x0 + l}`,
    l ? `Q${x0},${y1} ${x0},${y1 - l}` : '',
    `V${y0 + l}`,
    l ? `Q${x0},${y0} ${x0 + l},${y0}` : '',
    'Z',
  ].join('')
}

/** Lays out the API's nodes and links with d3-sankey and draws them: the
 * server decided every value, this only places them (issue #115). Light
 * links shaded from the source's colour to the target's; wide rounded
 * nodes; labels on two lines (name; amount in mono figures) beside each
 * node, without a halo, hidden where they would crowd and shown passing
 * over the node, which also brings its links forward.
 *
 * The chart is laid out at the width its card really has (issue #125):
 * drawn one to one, its text keeps its size and its lines stay sharp on
 * any screen, instead of a fixed drawing scaled up or down. */
export function Sankey({ nodes, links, height = 560, compact = false }: { nodes: DrawnNode[]; links: SankeyLink[]; height?: number; compact?: boolean }) {
  const ref = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    setWidth(Math.round(el.getBoundingClientRect().width))
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(([e]) => e && setWidth(Math.round(e.contentRect.width)))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return (
    <div ref={ref} className="sankey-wrap" style={{ minHeight: height }}>
      {width > 0 && <SankeyChart nodes={nodes} links={links} width={width} height={height} compact={compact} />}
    </div>
  )
}

function SankeyChart({ nodes, links, width, height, compact }: { nodes: DrawnNode[]; links: SankeyLink[]; width: number; height: number; compact: boolean }) {
  const hidden = usePrivate()
  const uid = useId().replace(/:/g, '')
  const [hover, setHover] = useState<string | null>(null)
  if (nodes.length === 0) return null
  const layout = sankey<N, L>()
    .nodeId((n) => n.id)
    .nodeWidth(compact ? 12 : 16)
    .nodePadding(nodePadding(nodes, height, compact ? 18 : 22))
    .nodeAlign((n) => (n as N).column - 1)
    .nodeSort(null)
    .extent([
      [16, 12],
      [width - 16, height - 12],
    ])
  const graph: SankeyGraph<N, L> = layout({ nodes: nodes.map((n) => ({ ...n })), links: links.map((l) => ({ ...l })) })
  // The colour a link starts from and ends with: into the income total it
  // keeps its source's colour all the way.
  const ends = (l: L) => {
    const s = l.source as N
    const t = l.target as N
    return [s.color, t.kind === 'income_total' ? s.color : t.color] as const
  }
  // Labels face the middle of the chart: right of the nodes in its left
  // half, left of those in its right half, so the chart uses the whole
  // width and no label runs off an edge.
  const right = (n: N) => (n.x0 ?? 0) < width / 2
  // A long name stops before the column beside it (issue #269); the whole
  // one is in the node's title.
  const xs = [...new Set(graph.nodes.map((n) => n.x0 ?? 0))].sort((a, b) => a - b)
  const between = Math.min(...xs.slice(1).map((v, i) => v - xs[i]!))
  const room = Math.floor((between - (compact ? 120 : 44)) / 7.4)
  // The middle of a node's label: the two lines stay inside the chart even
  // for a node at its very top or bottom (issue #127).
  const labelMid = (n: N) => Math.min(Math.max(((n.y0 ?? 0) + (n.y1 ?? 0)) / 2, 16), height - 22)
  const shown = visibleLabels(
    graph.nodes.map((n) => ({ id: n.id, column: n.column, right: right(n), value: n.value, mid: labelMid(n) })),
    compact ? LABEL_ROOM_COMPACT : LABEL_ROOM,
  )
  const touches = (l: L) => hover !== null && ((l.source as N).id === hover || (l.target as N).id === hover)
  return (
    <svg viewBox={`0 0 ${width} ${height}`} width={width} height={height} className={`sankey ${hover ? 'focus' : ''}`} role="img">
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
        const mid = labelMid(n)
        const r = right(n)
        const x = r ? x1 + 10 : x0 - 10
        return (
          <g key={n.id} className={`sankey-node ${shown.has(n.id) ? '' : 'quiet'} ${hover === n.id ? 'on' : ''}`}
            onMouseEnter={() => setHover(n.id)} onMouseLeave={() => setHover(null)}>
            <path d={nodePath(x0, y0, x1, y0 + h, !(n.targetLinks?.length ?? 0), !(n.sourceLinks?.length ?? 0), compact ? 6 : 8)} fill={n.color} />
            <rect x={x0 - 6} y={y0 - 4} width={x1 - x0 + 12} height={h + 8} fill="transparent" />
            <text x={x} y={mid - 3} textAnchor={r ? 'start' : 'end'} className="sankey-label">
              {cut(n.label, room)}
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
