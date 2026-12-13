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
