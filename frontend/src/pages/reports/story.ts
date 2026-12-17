// The year told one card at a time (frame 78B, issue #236).
import type { YearReview } from '../../api/types'

export type StoryCard = 'putAside' | 'where' | 'investments' | 'recurring' | 'budgets' | 'numbers'

/** The year the story tells on a day: the current one from 15 December,
 * the one just ended in January, none otherwise. */
export function storyYear(today: string): number | null {
  const y = Number(today.slice(0, 4))
  const md = today.slice(5)
  if (md >= '12-15') return y
  if (md <= '01-31') return y - 1
  return null
}

/** The cards of a review, leaving out those with nothing to tell. */
export function storyCards(y: YearReview): StoryCard[] {
  const cards: StoryCard[] = ['putAside', 'where']
  if (y.investments) cards.push('investments')
  if (y.recurring.series.length > 0) cards.push('recurring')
  if (y.budgets.items.length > 0) cards.push('budgets')
  cards.push('numbers')
  return cards
}

const KEY = (year: number) => `penny-story-hidden-${year}`

/** Whether this browser hid the notice of a year. */
export function noticeHidden(year: number): boolean {
  try {
    return localStorage.getItem(KEY(year)) === '1'
  } catch {
    return false
  }
}

export function hideNotice(year: number): void {
  try {
    localStorage.setItem(KEY(year), '1')
  } catch {
    // A private window may refuse storage: the notice then comes back.
  }
}
