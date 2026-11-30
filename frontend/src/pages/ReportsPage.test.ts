import { describe, expect, it } from 'vitest'
import type { SankeyLink } from '../api/types'
import type { DrawnNode } from '../components/charts/Sankey'
import { foldSmallGroups } from './ReportsPage'

const node = (id: string, kind: DrawnNode['kind'], value: number, column: number): DrawnNode => ({
  id, kind, value, column, category_id: null, parent_id: null, label: id, color: '#000',
})

describe('foldSmallGroups', () => {
  it('merges small groups and keeps every node balanced', () => {
    const nodes = [
      node('in:a', 'income_leaf', 1000, 1), node('total', 'income_total', 1000, 2),
      node('group:big', 'expense_group', 500, 3), node('group:s1', 'expense_group', 10, 3), node('group:s2', 'expense_group', 15, 3),
      node('out:x', 'expense_leaf', 6, 4), node('out:y', 'expense_leaf', 4, 4), node('left_over', 'left_over', 475, 3),
    ]
    const links: SankeyLink[] = [
      { source: 'in:a', target: 'total', value: 1000 }, { source: 'total', target: 'group:big', value: 500 },
      { source: 'total', target: 'group:s1', value: 10 }, { source: 'total', target: 'group:s2', value: 15 },
      { source: 'group:s1', target: 'out:x', value: 6 }, { source: 'group:s1', target: 'out:y', value: 4 },
      { source: 'total', target: 'left_over', value: 475 },
    ]
    const f = foldSmallGroups(nodes, links)
    expect(f.nodes.map((n) => n.id)).toEqual(['in:a', 'total', 'group:big', 'group:small', 'left_over'])
    const out = f.links.filter((l) => l.source === 'total').reduce((s, l) => s + l.value, 0)
    expect(out).toBe(1000)
    expect(f.links.some((l) => l.target === 'out:x')).toBe(false)
  })
  it('puts the folded groups before Investimenti', () => {
    const nodes = [
      node('total', 'income_total', 1000, 2), node('group:big', 'expense_group', 500, 3),
      node('group:s1', 'expense_group', 10, 3), node('group:s2', 'expense_group', 15, 3),
      node('investments', 'investments', 300, 3), node('invested', 'invested', 280, 4), node('investment_fees', 'investment_fees', 20, 4),
      node('left_over', 'left_over', 175, 3),
    ]
    const links: SankeyLink[] = [
      { source: 'total', target: 'group:big', value: 500 }, { source: 'total', target: 'group:s1', value: 10 },
      { source: 'total', target: 'group:s2', value: 15 }, { source: 'total', target: 'investments', value: 300 },
      { source: 'investments', target: 'invested', value: 280 }, { source: 'investments', target: 'investment_fees', value: 20 },
      { source: 'total', target: 'left_over', value: 175 },
    ]
    const f = foldSmallGroups(nodes, links)
    expect(f.nodes.map((n) => n.id)).toEqual(['total', 'group:big', 'group:small', 'investments', 'invested', 'investment_fees', 'left_over'])
    expect(f.links.filter((l) => l.source === 'investments')).toHaveLength(2)
  })
  it('leaves a single small group alone', () => {
    const nodes = [node('total', 'income_total', 1000, 2), node('group:s1', 'expense_group', 10, 3)]
    expect(foldSmallGroups(nodes, []).nodes).toHaveLength(2)
  })
})
