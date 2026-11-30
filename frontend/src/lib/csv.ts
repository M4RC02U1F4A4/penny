// CSV for spreadsheets set to Italian: semicolon separated, decimal comma.

function cell(v: string): string {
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
