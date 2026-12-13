import { useState, type CSSProperties, type DragEvent, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { GripVertical, Plus, Search, Trash2, Zap } from 'lucide-react'
import { ApiError } from '../api/client'
import { useBudgets, useCategories, useCategoryReport, useSummary, useWrite, writes } from '../api/queries'
import type { Category } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { CATEGORY_ICONS, COLORS, Icon } from '../components/Icon'
import { LoadError } from '../components/LoadError'
import { useConfirm } from '../components/Confirm'
import { Panel } from '../components/Shell'
import { fieldText, formErrorText, ui } from '../i18n'
import { budgetsDeletedWith } from '../lib/budgets'
import { relativeDay, today } from '../lib/dates'
import { formatCents } from '../lib/money'
import { showError } from '../lib/notice'
import { matches } from '../lib/search'
import { Page, useCustomPanel } from './panels'
import '../styles/categories.css'

function lastUsed(d: string | null, now: string): string {
  if (!d) return ui.categories.never
  return relativeDay(d, now)
}

/** A category's movements with those of its subcategories. */
function countWithChildren(c: Category, all: Category[]): number {
  return c.transaction_count + all.filter((k) => k.parent_id === c.id).reduce((s, k) => s + k.transaction_count, 0)
}

/** The panel of a category (id) or of a new one (null). It reads the list
 * itself, so a subcategory added from it shows up in it. */
function CategoryPanel({ id, onClose, parentFor }: { id: string | null; onClose: () => void; parentFor?: string }) {
  const all = useCategories().data ?? []
  const budgets = useBudgets(true).data ?? []
  const category = (id && all.find((c) => c.id === id)) || null
  const system = !!category?.system_key
  const children = category ? all.filter((c) => c.parent_id === category.id) : []
  const [name, setName] = useState(category?.name ?? '')
  const [color, setColor] = useState(category?.color ?? COLORS[1]!)
  const [icon, setIcon] = useState(category?.icon ?? 'tag')
  const [parent, setParent] = useState(category?.parent_id ?? parentFor ?? '')
  const [moveTo, setMoveTo] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  const save = useWrite(async () => {
    const body = system ? { color, icon } : { name: name.trim(), color, icon, parent_id: parent || null }
    return category ? writes.updateCategory({ id: category.id, ...body }) : writes.createCategory(body)
  })
  const remove = useWrite(writes.deleteCategory)
  const ask = useConfirm()
  const count = category ? countWithChildren(category, all) : 0
  const withBudgets = category ? budgetsDeletedWith(category.id, budgets, all) : 0
  const tops = all.filter((c) => !c.parent_id && !c.system_key && c.id !== category?.id)
  const fail = (e: unknown) => setError(e instanceof ApiError ? e : new ApiError(0, 'fallback', ''))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    save.mutate(undefined, { onSuccess: onClose, onError: fail })
  }
  const shownColor = parent ? (all.find((c) => c.id === parent)?.color ?? color) : color
  // Deleted meanwhile: the panel is about to close.
  if (id && !category) return null
  return (
    <form className="panel-form" onSubmit={submit}>
      <Panel
        title={category ? category.name : ui.categories.new}
        icon={<Tinted color={shownColor} icon={icon} />}
        onClose={onClose}
        footer={
          <>
            {category && !system ? (
              <button
                type="button"
                className="btn danger"
                onClick={async () => {
                  const to = all.find((c) => c.id === moveTo)
                  const lines = [to && ui.confirm.categoryMoves(to.name), withBudgets > 0 && ui.confirm.categoryBudgets(withBudgets)].filter(Boolean)
                  const ok = await ask({ title: ui.confirm.category(category.name), body: lines.length > 0 ? lines.join(' ') : undefined })
                  if (ok) remove.mutate({ id: category.id, move_to: moveTo || null }, { onSuccess: onClose, onError: fail })
                }}
              >
                <Trash2 />
                {ui.actions.delete}
              </button>
            ) : (
              <span />
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {ui.actions.save}
            </button>
          </>
        }
      >
        {formErrorText(error, ['name']) && <div className="form-error">{formErrorText(error, ['name'])}</div>}
        <div className="field">
          <label htmlFor="c-name">{ui.categories.name}</label>
          <input id="c-name" className="input" value={name} onChange={(e) => setName(e.target.value)} readOnly={system} aria-invalid={!!error?.fieldCode('name')} />
          {error?.fieldCode('name') && <span className="field-error">{fieldText(error.fieldCode('name'))}</span>}
          {system && (
            <span className="small muted">
              <span className="tag system">
                <Zap />
                {ui.categories.automatic}
              </span>{' '}
              {ui.categories.systemNote}
            </span>
          )}
        </div>
        {!system && !category?.parent_id && children.length === 0 && (
          <div className="field">
            <label htmlFor="c-parent">{ui.categories.parent}</label>
            <select id="c-parent" className="input" value={parent} onChange={(e) => setParent(e.target.value)}>
              <option value="">{ui.categories.noParent}</option>
              {tops.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>
        )}
        {!parent && (
          <div className="field">
            <span className="label">{ui.categories.color}</span>
            <div className="swatches">
              {COLORS.map((c) => (
                <button type="button" key={c} className="swatch" style={{ '--c': c } as CSSProperties} aria-pressed={c === color} aria-label={c} onClick={() => setColor(c)} />
              ))}
            </div>
          </div>
        )}
        <div className="field">
          <span className="label">{ui.categories.icon}</span>
          <div className="icons">
            {CATEGORY_ICONS.map((n) => (
              <button type="button" key={n} className="icon-choice" aria-pressed={n === icon} aria-label={n} onClick={() => setIcon(n)}
                style={{ '--c': shownColor } as CSSProperties}>
                <Icon name={n} />
              </button>
            ))}
          </div>
        </div>
        {category && !category.parent_id && !system && (
          <div className="field">
            <span className="label">{ui.categories.subcategories}</span>
            <div className="subs">
              {children.map((c) => (
                <div key={c.id} className="sub">
                  <GripVertical className="grip" />
                  {c.name}
                  <span className="faint">{ui.categories.movements(c.transaction_count)}</span>
                </div>
              ))}
              <SubAdd parent={category} />
            </div>
          </div>
        )}
        {category && !system && (
          <div className="field">
            <label htmlFor="c-move">{ui.categories.mergeOrDelete}</label>
            <select id="c-move" className="input" value={moveTo} onChange={(e) => setMoveTo(e.target.value)}>
              <option value="">{ui.categories.moveTo(count)} {ui.categories.moveToNone.toLowerCase()}</option>
              {all
                .filter((c) => c.id !== category.id && c.parent_id !== category.id && !c.system_key)
                .map((c) => (
                  <option key={c.id} value={c.id}>
                    {ui.categories.moveTo(count)} {c.parent_id ? `${all.find((p) => p.id === c.parent_id)?.name} › ` : ''}
                    {c.name}
                  </option>
                ))}
            </select>
          </div>
        )}
      </Panel>
    </form>
  )
}

function SubAdd({ parent }: { parent: Category }) {
  const [name, setName] = useState('')
  const [adding, setAdding] = useState(false)
  const add = useWrite(writes.createCategory)
  if (!adding)
    return (
      <button type="button" className="sub add" onClick={() => setAdding(true)}>
        <Plus />
        {ui.categories.addSub}
      </button>
    )
  return (
    <div className="sub">
      <input
        className="input"
        autoFocus
        value={name}
        onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            if (name.trim()) add.mutate({ name: name.trim(), parent_id: parent.id, icon: parent.icon, color: parent.color }, { onSuccess: () => { setName(''); setAdding(false) } })
          }
          if (e.key === 'Escape') setAdding(false)
        }}
      />
    </div>
  )
}

/** The list with the siblings ids in that order, in the places they held,
 * each with its new sort_order. */
export function reorderSiblings(all: Category[], ids: string[]): Category[] {
  const byId = new Map(all.map((c) => [c.id, c]))
  const moved = ids.map((id, i) => ({ ...byId.get(id)!, sort_order: i }))
  const set = new Set(ids)
  let k = 0
  return all.map((c) => (set.has(c.id) ? moved[k++]! : c))
}

/** Drag and drop: the rows move at once, the server gets only the changed
 * positions; on failure the old order comes back, there and here, and the
 * error is shown. */
function useReorder() {
  const qc = useQueryClient()
  return async (ids: string[]) => {
    const before = qc.getQueryData<Category[]>(['categories'])
    if (!before) return
    await qc.cancelQueries({ queryKey: ['categories'] })
    qc.setQueryData(['categories'], reorderSiblings(before, ids))
    const was = new Map(before.map((c) => [c.id, c.sort_order]))
    const changed = ids.map((id, i) => ({ id, i })).filter(({ id, i }) => was.get(id) !== i)
    const done: string[] = []
    try {
      for (const { id, i } of changed) {
        await writes.updateCategory({ id, sort_order: i })
        done.push(id)
      }
    } catch (e) {
      qc.setQueryData(['categories'], before)
      await Promise.allSettled(done.map((id) => writes.updateCategory({ id, sort_order: was.get(id)! })))
      showError(e)
    } finally {
      void qc.invalidateQueries({ queryKey: ['categories'] })
    }
  }
}

export function CategoriesPage() {
  const categoriesQ = useCategories()
  const categories = categoriesQ.data ?? []
  const now = today()
  const year = now.slice(0, 4)
  const report = useCategoryReport({ from: `${year}-01-01`, to: `${year}-12-31` }).data ?? []
  const [q, setQ] = useState('')
  const [dragged, setDragged] = useState<string | null>(null)
  const panel = useCustomPanel()
  const [openId, setOpenId] = useState<string | null>(null)
  const reorder = useReorder()

  // Management costs are not expenses, so the category report leaves them
  // out: Investimenti and Spese di gestione show the year's from the summary.
  // Cashback is an ordinary income category of the report (issue #133).
  const fees = useSummary({ from: `${year}-01-01`, to: `${year}-12-31` }).data?.investment_fees
  const net = (id: string) => {
    const key = categories.find((c) => c.id === id)?.system_key
    if (key === 'investments' || key === 'investment_fees') return fees ? -fees : undefined
    return report.find((r) => r.category_id === id)?.net
  }
  const lastOf = (c: Category) =>
    [c.last_used, ...categories.filter((k) => k.parent_id === c.id).map((k) => k.last_used)].filter(Boolean).sort().pop() ?? null
  const match = (c: Category) => matches(c.name, q)
  const tops = categories.filter((c) => !c.parent_id)
  const visible = tops.filter((p) => match(p) || categories.some((c) => c.parent_id === p.id && match(c)))

  const open = (c: Category | null, parentFor?: string) => {
    setOpenId(c?.id ?? null)
    panel.open(
      <CategoryPanel key={c?.id ?? 'new' + (parentFor ?? '')} id={c?.id ?? null} parentFor={parentFor}
        onClose={() => { setOpenId(null); panel.close() }} />,
    )
  }

  const drop = (e: DragEvent, target: Category) => {
    e.preventDefault()
    if (!dragged || dragged === target.id) return
    const siblings = categories.filter((c) => c.parent_id === target.parent_id)
    const from = siblings.findIndex((c) => c.id === dragged)
    const to = siblings.findIndex((c) => c.id === target.id)
    if (from < 0 || to < 0) return
    const ids = siblings.map((c) => c.id)
    ids.splice(to, 0, ...ids.splice(from, 1))
    void reorder(ids)
    setDragged(null)
  }

  const row = (c: Category, child: boolean) => {
    const kids = categories.filter((k) => k.parent_id === c.id)
    const n = net(c.id)
    const selected = openId === c.id || (openId !== null && c.parent_id === openId)
    return (
      <tr
        key={c.id}
        className={`${child ? 'child' : ''} ${selected ? 'selected' : ''}`}
        draggable={!c.system_key}
        onDragStart={() => setDragged(c.id)}
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => drop(e, c)}
        onClick={() => open(c)}
      >
        <td className="grip-cell">{!c.system_key && !child && <GripVertical className="grip" />}</td>
        <td>
          <span className="cat-name">
            {child && <span className="elbow" />}
            <Tinted color={categoryColor(c, categories)} icon={c.icon} className={child ? 'small-ic' : ''} />
            <b>{c.name}</b>
            {kids.length > 0 && <span className="faint">{ui.categories.subcount(kids.length)}</span>}
            {c.system_key && (
              <span className="tag system">
                <Zap />
                {ui.categories.automatic}
              </span>
            )}
          </span>
        </td>
        <td className="num">{countWithChildren(c, categories)}</td>
        <td className={`num ${n && n > 0 ? 'up' : n && n < 0 ? 'down' : ''}`}>{n ? formatCents(n, { sign: n > 0 }) : '—'}</td>
        <td className="muted">{lastUsed(lastOf(c), now)}</td>
      </tr>
    )
  }

  return (
    <Page
      title={ui.categories.title}
      phone={{
        primary: { label: ui.categories.new, onClick: () => open(null) },
        search: (
          <label className="btn search">
            <Search />
            <input className="search-input" placeholder={ui.categories.search} value={q} onChange={(e) => setQ(e.target.value)} />
          </label>
        ),
      }}
      actions={
        <>
          <label className="btn search">
            <Search />
            <input className="search-input" placeholder={ui.categories.search} value={q} onChange={(e) => setQ(e.target.value)} />
          </label>
          <button type="button" className="btn dark" onClick={() => open(null)}>
            <Plus />
            {ui.categories.new}
          </button>
        </>
      }
    >
      <div className="card cat-card">
        {categoriesQ.isError && <LoadError error={categoriesQ.error} />}
        <table className="cat-table">
          <thead>
            <tr>
              <th />
              <th>{ui.categories.cols.name}</th>
              <th>{ui.categories.cols.count}</th>
              <th>{ui.categories.cols.net(Number(year))}</th>
              <th>{ui.categories.cols.last}</th>
            </tr>
          </thead>
          <tbody>
            {visible.flatMap((p) => [row(p, false), ...categories.filter((c) => c.parent_id === p.id).map((c) => row(c, true))])}
          </tbody>
        </table>
      </div>
    </Page>
  )
}
