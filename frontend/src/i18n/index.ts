// The words of the interface in the language the user chose (issue #154).
// Italian is the reference: every other dictionary has its keys, checked by
// i18n.test.ts. `ui` is a live binding: setLanguage swaps it, and the app
// draws itself again (App keys its pages on the language).

import { ApiError } from '../api/client'
import { de } from './de'
import { en } from './en'
import { es } from './es'
import { fr } from './fr'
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

const dictionaries: Record<Lang, Dict> = { it, en, fr, es, de }

/** The dictionary of a language, for showing one language in another's
 * page (the picker's samples). */
export function dictionary(code: Lang): Dict {
  return dictionaries[code]
}

/** "27 nov · 1.234,56": how a date and an amount read in a dictionary. */
export function formatSample(d: Dict): string {
  return `${d.dates.dayMonth(27, d.dates.monthsShort[10]!)} · 1${d.format.group}234${d.format.decimal}56`
}

export let ui: Dict = it
export let language: Lang = 'it'

export function isLang(v: unknown): v is Lang {
  return typeof v === 'string' && LANGUAGES.some((l) => l.code === v)
}

/** Switches the interface to a language. */
export function setLanguage(code: Lang) {
  language = code
  ui = dictionaries[code]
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

/** A word of a dictionary by a key that comes from outside (the server's
 * codes): only the dictionary's own keys, never what every object has, like
 * `constructor` (issue #217). */
function word(words: Record<string, string>, key: string | undefined | null): string | undefined {
  return key && Object.hasOwn(words, key) ? words[key] : undefined
}

/** The words for an error: an ApiError by its code, or a code itself; the
 * general words for anything else. */
export function errorText(error: unknown): string {
  const code = error instanceof ApiError ? error.code : typeof error === 'string' ? error : undefined
  return word(ui.errors, code) || ui.errors.fallback!
}

export function fieldText(code: string | undefined): string {
  return word(ui.fields, code) || word(ui.errors, code) || ui.fields.invalid!
}

/** The interface's name of a category the server creates, by its key. */
export function systemCategoryName(key: string | undefined | null): string | undefined {
  return word(ui.systemCategories, key)
}

/** The message on top of a form: the error's own text; for a validation
 * error, the general one only when it names a field the form has no place
 * for (the others show under their fields). */
export function formErrorText(error: { code: string; fields: { field: string }[] } | null | undefined, slots: string[]): string | null {
  if (!error) return null
  if (error.code !== 'validation_failed') return errorText(error.code)
  return error.fields.some((f) => !slots.includes(f.field)) ? errorText(error.code) : null
}
