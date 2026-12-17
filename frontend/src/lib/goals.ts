// What the goals' cards say (issue #237): where a goal lives, how it is
// doing, and how much of an account its pots leave free.
import type { Account, Goal } from '../api/types'
import { ui } from '../i18n'
import { formatDayMonth, formatMonthYear } from './dates'
import { formatCents } from './money'

const eur = (v: number) => formatCents(v, { currency: true, cents: 'none' })

/** Where the money of a goal is, and by when: «Conto deposito · entro
 * agosto 2027», «salvadanaio in Conto risparmio · senza scadenza». */
export function goalWhere(g: Goal, accounts: Account[], year: number): string {
  const name = (id: string) => accounts.find((a) => a.id === id)?.name ?? ''
  const parts: string[] = []
  if (g.kind === 'pot') parts.push(ui.goals.potIn(name(g.account_id ?? '')))
  else {
    parts.push(g.account_ids.map(name).join(', '))
    if (g.since) parts.push(ui.goals.since(formatDayMonth(g.since, year)))
  }
  parts.push(g.due ? ui.goals.by(formatMonthYear(g.due)) : ui.goals.noDate)
  return parts.join(' · ')
}

/** The status line under a goal's bar, and its tone. */
export function goalStatus(g: Goal): { text: string; tone: '' | 'up' | 'amb' } {
  switch (g.status) {
    case 'reached':
      return { text: ui.goals.reached, tone: 'up' }
    case 'on_track':
      return { text: ui.goals.onTrack(eur(Math.max(0, g.pace)), eur(g.needed ?? 0)), tone: 'up' }
    case 'behind':
      return { text: ui.goals.behind(eur(Math.max(0, g.pace)), eur(g.needed ?? 0)), tone: 'amb' }
    default:
      return { text: '', tone: '' }
  }
}

/** How much of an account its pots, not archived, leave free. */
export function freeOf(balance: number, pots: Goal[]): number {
  return balance - pots.filter((p) => !p.archived).reduce((s, p) => s + p.saved, 0)
}

/** The share of the target saved, 0 to 100. */
export function goalShare(g: Goal): number {
  return Math.max(0, Math.min(100, (g.saved / g.target) * 100))
}
