import { useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from 'react'
import type { Category } from '../api/types'
import { it } from '../i18n/it'
import { categoryColor } from './CategoryPill'

/** A row of the category menu: a category (top level or under its parent),
 * or "Nessuna categoria" (category null). */
export interface CategoryOption {
  category: Category | null
  child: boolean
  parent?: Category
}

const fold = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

/** The categories one can pick, in the order of the list, parents before
 * their children: the system ones are left out except Cashback (assignable
 * by hand, issue #110) and, with withFees, Spese di gestione (a management
 * cost of a cash account, issue #107). With a query, a category matches by
 * name; a parent that matches brings its children, a child that matches
 * comes alone, with its parent beside it (issue #111). */
export function categoryOptions(categories: Category[], query: string, withFees = false, required = false): CategoryOption[] {
  const pickable = (c: Category) => !c.system_key || c.system_key === 'cashback' || (withFees && c.system_key === 'investment_fees')
  const byId = new Map(categories.map((c) => [c.id, c]))
  const tops = categories.filter((c) => !c.parent_id && (pickable(c) || categories.some((k) => k.parent_id === c.id && pickable(k))))
  const q = fold(query.trim())
  const out: CategoryOption[] = q || required ? [] : [{ category: null, child: false }]
  for (const top of tops) {
    const kids = categories.filter((c) => c.parent_id === top.id && pickable(c))
    const topMatches = !q || fold(top.name).includes(q)
    if (topMatches && pickable(top)) out.push({ category: top, child: false })
    for (const k of kids) if (topMatches || fold(k.name).includes(q)) out.push({ category: k, child: true, parent: byId.get(top.id) })
  }
  return out
}

/** The label of a picked category: "Cibo › Spesa" for a subcategory. */
export function categoryLabel(c: Category | undefined, categories: Category[]): string {
  if (!c) return ''
  const parent = categories.find((p) => p.id === c.parent_id)
  return parent ? `${parent.name} › ${c.name}` : c.name
}

/** The name with the matched part in bold. */
function Highlight({ text, query }: { text: string; query: string }): ReactNode {
  const q = fold(query.trim())
  const at = q ? fold(text).indexOf(q) : -1
  if (at < 0) return text
  return (
    <>
      {text.slice(0, at)}
      <mark>{text.slice(at, at + q.length)}</mark>
      {text.slice(at + q.length)}
    </>
  )
}

/** The category field of the movement and series panels (issue #111):
 * typing filters the menu; arrows and Enter pick, Escape closes. */
export function CategoryInput({ id, value, onChange, categories, withFees, required }: {
  id: string
  value: string
  onChange: (v: string) => void
  categories: Category[]
  withFees?: boolean
  /** No "Nessuna categoria": a budget needs one (issue #135). */
  required?: boolean
}) {
  const [query, setQuery] = useState<string | null>(null)
  const [active, setActive] = useState(0)
  const menu = useRef<HTMLDivElement>(null)
  const open = query !== null
  const selected = categories.find((c) => c.id === value)
  const options = open ? categoryOptions(categories, query, withFees, required) : []

  const pick = (o: CategoryOption | undefined) => {
    if (o) onChange(o.category?.id ?? '')
    setQuery(null)
  }
  const move = (to: number) => {
    const n = Math.max(0, Math.min(options.length - 1, to))
    setActive(n)
    menu.current?.children[n]?.scrollIntoView({ block: 'nearest' })
  }
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (!open) {
        setQuery('')
        setActive(0)
      } else move(active + (e.key === 'ArrowDown' ? 1 : -1))
    } else if (e.key === 'Enter' && open) {
      e.preventDefault()
      pick(options[active])
    } else if (e.key === 'Escape' && open) {
      e.preventDefault()
      e.stopPropagation()
      setQuery(null)
    }
  }

  return (
    <div className="combo cat-combo">
      {selected && !open && <span className="dot" style={{ '--c': categoryColor(selected, categories) } as CSSProperties} />}
      <input
        id={id}
        className={`input ${selected && !open ? 'with-dot' : ''}`}
        value={open ? query : selected ? categoryLabel(selected, categories) : ''}
        placeholder={required ? it.form.pickCategory : it.form.noCategory}
        autoComplete="off"
        role="combobox"
        aria-expanded={open}
        aria-autocomplete="list"
        onFocus={(e) => {
          setQuery('')
          setActive(Math.max(0, categoryOptions(categories, '', withFees).findIndex((o) => (o.category?.id ?? '') === value)))
          e.target.select()
        }}
        onChange={(e) => {
          setQuery(e.target.value)
          setActive(0)
        }}
        onKeyDown={onKey}
        onBlur={() => setTimeout(() => setQuery(null), 120)}
      />
      {open && (
        <div className="combo-menu cat-menu" role="listbox" ref={menu}>
          {options.length === 0 && <span className="cat-none">{it.form.noMatch}</span>}
          {options.map((o, i) => (
            <button
              type="button"
              role="option"
              key={o.category?.id ?? 'none'}
              aria-selected={i === active}
              className={o.child ? 'child' : ''}
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => setActive(i)}
              onClick={() => pick(o)}
            >
              {o.category ? (
                <>
                  <span className="dot" style={{ '--c': categoryColor(o.category, categories) } as CSSProperties} />
                  <span>
                    <Highlight text={o.category.name} query={query} />
                  </span>
                  {o.child && query && <small>{o.parent?.name}</small>}
                </>
              ) : (
                <span className="muted">{it.form.noCategory}</span>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
