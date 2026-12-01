// The words of the interface in the language the user chose (issue #154).
// Italian is the reference: every other dictionary has its keys, checked by
// i18n.test.ts. `ui` is a live binding: setLanguage swaps it, and the app
// draws itself again (App keys its pages on the language).

import { it } from './it'

export type Dict = typeof it
export type Lang = 'it' | 'en' | 'fr' | 'es' | 'de'

/** The languages in the order the picker lists them, each named in itself. */
export const LANGUAGES: { code: Lang; name: string }[] = [
  { code: 'it', name: 'Italiano' },
  { code: 'en', name: 'English' },
  { code: 'fr', name: 'Français' },
  { code: 'es', name: 'Español' },
  { code: 'de', name: 'Deutsch' },
]

const dictionaries: Partial<Record<Lang, Dict>> = { it }

export function registerDictionary(code: Lang, dict: Dict) {
  dictionaries[code] = dict
}

export let ui: Dict = it
export let language: Lang = 'it'

export function isLang(v: unknown): v is Lang {
  return typeof v === 'string' && LANGUAGES.some((l) => l.code === v)
}

/** Switches the interface to a language; one without a dictionary falls
 * back to Italian. */
export function setLanguage(code: Lang) {
  const dict = dictionaries[code]
  language = dict ? code : 'it'
  ui = dict ?? it
  if (typeof document !== 'undefined') document.documentElement.lang = language
}

/** The language to use: the one saved on the account, else the first of the
 * browser's languages Penny speaks, else Italian. */
export function resolveLanguage(saved: string | null | undefined, browser: readonly string[] = typeof navigator === 'undefined' ? [] : navigator.languages ?? [navigator.language]): Lang {
  if (isLang(saved)) return saved
  for (const tag of browser) {
    const base = tag.toLowerCase().split('-')[0]
    if (isLang(base)) return base
  }
  return 'it'
}

export function errorText(code: string | undefined): string {
  return (code && ui.errors[code]) || ui.errors.fallback!
}

export function fieldText(code: string | undefined): string {
  return (code && (ui.fields[code] || ui.errors[code])) || ui.fields.invalid!
}

/** The message on top of a form: the error's own text; for a validation
 * error, the general one only when it names a field the form has no place
 * for (the others show under their fields). */
export function formErrorText(error: { code: string; fields: { field: string }[] } | null | undefined, slots: string[]): string | null {
  if (!error) return null
  if (error.code !== 'validation_failed') return errorText(error.code)
  return error.fields.some((f) => !slots.includes(f.field)) ? errorText(error.code) : null
}
