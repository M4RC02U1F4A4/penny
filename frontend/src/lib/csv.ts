// CSV for spreadsheets set to Italian: semicolon separated, decimal comma.

/** A text that a spreadsheet would run as a formula ("=…", "+…", "-…", "@…")
 * gets a leading apostrophe; an amount ("-1742,35") is left a number. */
function defuse(v: string): string {
  if (/^-?\d+(,\d+)?$/.test(v)) return v
  return /^[=+\-@\t\r]/.test(v) ? `'${v}` : v
}

function cell(raw: string): string {
  const v = defuse(raw)
  return /[";\n\r]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v
}

export function toCSV(rows: string[][]): string {
  return rows.map((r) => r.map(cell).join(';')).join('\r\n') + '\r\n'
}

/** Cents as a plain number with a decimal comma, no grouping: "-1742,35". */
export function csvAmount(cents: number): string {
  const negative = cents < 0
  const abs = Math.abs(cents)
  return `${negative ? '-' : ''}${Math.floor(abs / 100)},${String(abs % 100).padStart(2, '0')}`
}

export function download(name: string, text: string): void {
  const url = URL.createObjectURL(new Blob(['﻿' + text], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}
