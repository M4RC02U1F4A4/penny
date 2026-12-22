import { ui } from '../../i18n'

/** A round step of at least raw: 1, 2, 2,5 or 5 times a power of ten. */
export function niceStep(raw: number): number {
  const p = Math.pow(10, Math.floor(Math.log10(Math.max(raw, 1))))
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= raw) return m * p
  return 10 * p
}

/** An axis on whole steps: from the step at or below lo to the one at or
 * above hi, a tick on each. slack lets the last tick pass max by that much
 * (the yearly bars allow a cent). */
export function stepTicks(lo: number, hi: number, step: number, slack = 0): { min: number; max: number; ticks: number[] } {
  const min = Math.floor(lo / step) * step
  const max = Math.ceil(hi / step) * step
  const ticks: number[] = []
  for (let v = min; v <= max + slack; v += step) ticks.push(v)
  return { min, max, ticks }
}

/** A tick of the axis in thousands of euro, in the language's style:
 * "0,5k", "−1,25k" in Italian, "0.5k" in English. */
export function axisK(cents: number): string {
  if (cents === 0) return '0'
  // hundredths of a thousand euro: 1.000 cents each
  const h = Math.round(Math.abs(cents) / 1000)
  const whole = String(Math.floor(h / 100)).replace(/\B(?=(\d{3})+$)/g, ui.format.group)
  const frac = String(h % 100).padStart(2, '0').replace(/0+$/, '')
  return `${cents < 0 ? '−' : ''}${whole}${frac ? ui.format.decimal + frac : ''}k`
}

/** The room at the left of a chart for its longest tick label, in the 11px
 * text of .axis: a fixed margin cut "−20.000" (issue #269). */
export const axisRoom = (labels: string[]) => Math.max(36, 12 + 6.5 * Math.max(0, ...labels.map((l) => l.length)))
