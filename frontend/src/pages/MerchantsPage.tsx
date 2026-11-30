import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { ChevronRight, Merge, Plus, Search, Store } from 'lucide-react'
import { ApiError, patch, post } from '../api/client'
import { useAccounts, useCategories, useMerchants, useTransactions, useWrite } from '../api/queries'
import type { Merchant } from '../api/types'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { Panel } from '../components/Shell'
import { errorText, it } from '../i18n/it'
import { formatDayMonth, relativeDay, today } from '../lib/dates'
import { Page, useCustomPanel } from './panels'
import '../styles/merchants.css'

/** The panel of a merchant (id) or of a new one (null), on the live list. */
function MerchantPanel({ id, onClose }: { id: string | null; onClose: () => void }) {
  const all = useMerchants().data ?? []
  const m = (id && all.find((x) => x.id === id)) || null
  const [name, setName] = useState(m?.name ?? '')
  const [into, setInto] = useState('')
  const [error, setError] = useState<string | null>(null)
  const recent = useTransactions({ merchant: m?.id }, 3, !!m).data?.pages[0]
  const categories = useCategories().data ?? []
  const accounts = useAccounts(true).data ?? []
  const fail = (e: unknown) => setError(errorText(e instanceof ApiError ? e.code : undefined))
  const save = useWrite(() => (m ? patch(`/merchants/${m.id}`, { name: name.trim() }) : post('/merchants', { name: name.trim() })))
  const merge = useWrite(() => post(`/merchants/${m!.id}/merge`, { into }))
  const target = all.find((x) => x.id === into)
  const year = Number(today().slice(0, 4))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    save.mutate(undefined, { onSuccess: onClose, onError: fail })
  }
  // Merged or deleted meanwhile: the panel is about to close.
  if (id && !m) return null
  return (
    <form className="panel-form" onSubmit={submit}>
      <Panel
        title={m ? m.name : it.merchants.new}
        icon={
          <span className="ic" style={{ ['--c' as string]: '#10a861' }}>
            <Store />
          </span>
        }
        onClose={onClose}
        footer={
          <>
            {m ? (
              <button type="button" className="btn" disabled={!into || merge.isPending} onClick={() => merge.mutate(undefined, { onSuccess: onClose, onError: fail })}>
                <Merge />
                {it.merchants.merge}
              </button>
            ) : (
              <span />
            )}
            <button type="submit" className="btn dark" disabled={save.isPending || !name.trim()}>
              {m ? it.merchants.saveName : it.actions.save}
            </button>
          </>
        }
      >
        {error && <div className="form-error">{error}</div>}
        <div className="field">
          <label htmlFor="m-name">{it.merchants.name}</label>
          <input id="m-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus={!m} />
        </div>
        {m && (
          <>
            <div className="field">
              <span className="label">{it.merchants.movements(m.transaction_count)}</span>
              {recent && recent.items.length > 0 && (
                <div className="mini-list">
                  {recent.items.map((t) => (
                    <div className="mini-row" key={t.id}>
                      <span className="mini-main">
                        <b>{t.description || m.name}</b>
                        <small>
                          {[formatDayMonth(t.date, year), categories.find((c) => c.id === t.category_id)?.name, accounts.find((a) => a.id === t.account_id)?.name]
                            .filter(Boolean)
                            .join(' · ')}
                        </small>
                      </span>
                      <Money cents={t.amount} sign={t.amount > 0} tone="income" className="strong" />
                    </div>
                  ))}
                </div>
              )}
              <Link className="link-blue" to={`/movimenti?merchant=${m.id}`}>
                {it.merchants.openInTransactions}
              </Link>
            </div>
            <div className="field">
              <label htmlFor="m-into">{it.merchants.mergeInto}</label>
              <select id="m-into" className="input" value={into} onChange={(e) => setInto(e.target.value)}>
                <option value="">{it.merchants.pick}</option>
                {all
                  .filter((x) => x.id !== m.id)
                  .map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name}
                    </option>
                  ))}
              </select>
            </div>
            {target && <div className="note-box">{it.merchants.mergeNote(m.transaction_count, m.name, target.name)}</div>}
          </>
        )}
      </Panel>
    </form>
  )
}

export function MerchantsPage() {
  const merchantsQ = useMerchants()
  const merchants = merchantsQ.data ?? []
  const [q, setQ] = useState('')
  const [openId, setOpenId] = useState<string | null>(null)
  const panel = useCustomPanel()
  const now = today()
  const open = (m: Merchant | null) => {
    setOpenId(m?.id ?? null)
    panel.open(<MerchantPanel key={m?.id ?? 'new'} id={m?.id ?? null} onClose={() => { setOpenId(null); panel.close() }} />)
  }
  const shown = merchants.filter((m) => m.name.toLowerCase().includes(q.toLowerCase()))
  return (
    <Page
      title={it.merchants.title}
      actions={
        <>
          <label className="btn search">
            <Search />
            <input className="search-input" placeholder={it.merchants.search} value={q} onChange={(e) => setQ(e.target.value)} />
          </label>
          <button type="button" className="btn dark" onClick={() => open(null)}>
            <Plus />
            {it.merchants.new}
          </button>
        </>
      }
    >
      <div className="mer-hd muted">
        <span>{it.merchants.summary(merchants.length)}</span>
        <span>{it.merchants.sortByName}</span>
      </div>
      <div className="card mer-card">
        {merchantsQ.isError ? (
          <LoadError error={merchantsQ.error} />
        ) : merchants.length === 0 ? (
          <div className="empty">{it.merchants.none}</div>
        ) : (
          <table className="mer-table">
            <thead>
              <tr>
                <th />
                <th>{it.merchants.cols.name}</th>
                <th className="right">{it.merchants.cols.count}</th>
                <th className="right">{it.merchants.cols.last}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {shown.map((m) => (
                <tr key={m.id} className={openId === m.id ? 'selected' : ''} onClick={() => open(m)}>
                  <td>
                    <span className="letter">{m.name.charAt(0).toUpperCase()}</span>
                  </td>
                  <td className="mer-name">{m.name}</td>
                  <td className="right num">{m.transaction_count}</td>
                  <td className="right muted">{m.last_used ? relativeDay(m.last_used, now) : '—'}</td>
                  <td className="chev">
                    <ChevronRight />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </Page>
  )
}
