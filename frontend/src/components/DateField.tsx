import { useEffect, useRef, useState } from 'react'
import { CalendarDays } from 'lucide-react'
import { ui } from '../i18n'
import { dayFirst, readDate, typeDate } from '../lib/dateField'

/** A date field that reads and takes day / month / year in every language
 * (canvas frame 72, issue #206): a browser's own date field follows its
 * locale, month first in US English. The button opens the browser's
 * calendar; on a touch screen the native date input itself, transparent
 * over the button, takes the tap (issue #238). `value` and `onChange`
 * speak YYYY-MM-DD; while what is typed is not a date the value is empty,
 * and leaving the field says so. A form holding one that is not a date is
 * not submitted: it would save an optional date as none (issue #245). */
export function DateField({ id, value, onChange, min, required, className = '', 'aria-label': label }: {
  id?: string
  value: string
  onChange: (iso: string) => void
  min?: string
  required?: boolean
  className?: string
  'aria-label'?: string
}) {
  const sep = ui.form.datePlaceholder.charAt(2)
  const [text, setText] = useState(() => dayFirst(value, sep))
  const [bad, setBad] = useState(false)
  const picker = useRef<HTMLInputElement>(null)
  const field = useRef<HTMLInputElement>(null)
  // A date the form sets by itself (a reset, a preset) shows here too.
  useEffect(() => {
    if ((readDate(text) ?? '') !== value) {
      setText(dayFirst(value, sep))
      setBad(false)
    }
    // Only a change of value from outside moves the text.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value])
  const unreadable = text.trim() !== '' && !readDate(text)
  useEffect(() => {
    const form = field.current?.form
    if (!form || !unreadable) return
    // On the form itself, so before React's own handler at the root.
    const refuse = (e: Event) => {
      e.preventDefault()
      e.stopImmediatePropagation()
      setBad(true)
      field.current?.focus()
    }
    form.addEventListener('submit', refuse, true)
    return () => form.removeEventListener('submit', refuse, true)
  }, [unreadable])
  const type = (next: string) => {
    const t = typeDate(text, next, sep)
    setText(t)
    setBad(false)
    onChange(readDate(t) ?? '')
  }
  const leave = () => {
    const iso = readDate(text)
    if (iso) setText(dayFirst(iso, sep))
    else setBad(text.trim() !== '')
  }
  const pick = () => {
    const el = picker.current
    if (!el) return
    try {
      el.showPicker()
    } catch {
      el.focus()
      el.click()
    }
  }
  return (
    <span className={`datefield ${className}`.trim()}>
      <input ref={field} id={id} className="input num" type="text" inputMode="numeric" autoComplete="off" placeholder={ui.form.datePlaceholder}
        aria-label={label} aria-invalid={bad || undefined} required={required} value={text}
        onChange={(e) => type(e.target.value)} onBlur={leave} />
      <button type="button" className="datefield-pick" aria-label={ui.form.pickDate} onClick={pick}>
        <CalendarDays />
      </button>
      <input ref={picker} className="datefield-native" type="date" tabIndex={-1} aria-hidden value={value} min={min}
        onChange={(e) => {
          setText(dayFirst(e.target.value, sep))
          setBad(false)
          onChange(e.target.value)
        }} />
      {bad && <span className="field-error">{ui.form.invalidDate}</span>}
    </span>
  )
}
