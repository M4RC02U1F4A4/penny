// CSV for spreadsheets set to the interface's language: in Italian,
// semicolon separated with a decimal comma; in English, comma separated
// with a decimal point (ui.format, issue #154).

import { ui } from '../i18n'

/** A text that a spreadsheet would run as a formula ("=…", "+…", "-…", "@…")
 * gets a leading apostrophe; an amount ("-1742,35") is left a number.
 * toCSV applies it to every cell; a cell that adds something in front of a
 * text, like an indent, applies it to the text first (issue #220). */
export function defuse(v: string): string {
  if (/^-?\d+([.,]\d+)?$/.test(v)) return v
  return /^[=+\-@\t\r]/.test(v) ? `'${v}` : v
}

function cell(raw: string): string {
  const v = defuse(raw)
  const sep = ui.format.csvSeparator
  return v.includes(sep) || /["\n\r]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v
}

export function toCSV(rows: string[][]): string {
  return rows.map((r) => r.map(cell).join(ui.format.csvSeparator)).join('\r\n') + '\r\n'
}

/** Cents as a plain number with the language's decimal mark, no grouping:
 * "-1742,35" in Italian. */
export function csvAmount(cents: number): string {
  const negative = cents < 0
  const abs = Math.abs(cents)
  return `${negative ? '-' : ''}${Math.floor(abs / 100)}${ui.format.decimal}${String(abs % 100).padStart(2, '0')}`
}

/** The CSV as a file, with the byte order mark spreadsheets need to read
 * it as UTF-8. */
export function csvBlob(text: string): Blob {
  return new Blob(['﻿' + text], { type: 'text/csv;charset=utf-8' })
}
