/** Whether a report's table shows the month starting on start: every month
 * up to today, and a later one only with movements, so the columns always
 * add up to the totals (which are the whole period's). */
export function monthShown(start: string, now: string, moved: boolean): boolean {
  return start <= now || moved
}
