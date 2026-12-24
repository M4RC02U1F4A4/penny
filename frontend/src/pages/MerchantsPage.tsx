import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { ChevronRight, Merge, Plus, Store, Trash2 } from 'lucide-react'
import { patch, post } from '../api/client'
import { useAccounts, useCategories, useMerchants, useSeries, useTransactions, useWrite, writes } from '../api/queries'
import type { Merchant } from '../api/types'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { Panel, SearchBox } from '../components/Shell'
import { errorText, ui } from '../i18n'
import { formatDayMonth, relativeDay, today } from '../lib/dates'
import { matches } from '../lib/search'
import { Page, useCustomPanel } from './panels'
import '../styles/merchants.css'
import { useConfirm } from '../components/Confirm'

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
  const fail = (e: unknown) => setError(errorText(e))
  const save = useWrite(() => (m ? patch(`/merchants/${m.id}`, { name: name.trim() }) : post('/merchants', { name: name.trim() })))
  const merge = useWrite(() => post(`/merchants/${m!.id}/merge`, { into }))
  const remove = useWrite(writes.deleteMerchant)
  // Undefined until they arrive: the confirmation must not leave them out.
  const series = useSeries().data?.filter((s) => s.merchant_id === id).length
  const ask = useConfirm()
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
        title={m ? m.name : ui.merchants.new}
        icon={
          <span className="ic" style={{ ['--c' as string]: '#10a861' }}>
            <Store />
          </span>
        }
        onClose={onClose}
        footer={
          <>
            {m ? (
              <button
                type="button"
                className="btn danger"
                disabled={series === undefined || remove.isPending}
                onClick={async () => {
                  const used = m.transaction_count + series! > 0
                  const ok = await ask({ title: ui.confirm.merchant(m.name), body: used ? ui.confirm.merchantUsed(m.transaction_count, series!, m.name) : undefined })
                  if (ok) remove.mutate(m.id, { onSuccess: onClose, onError: fail })
                }}
              >
                <Trash2 />
                {ui.actions.delete}
              </button>
            ) : (
              <span />
            )}
            <button type="submit" className="btn dark" disabled={save.isPending || !name.trim()}>
              {m ? ui.merchants.saveName : ui.actions.save}
            </button>
          </>
        }
      >
        {error && <div className="form-error">{error}</div>}
        <div className="field">
          <label htmlFor="m-name">{ui.merchants.name}</label>
          <input id="m-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus={!m} />
        </div>
        {m && (
          <>
            <div className="field">
              <span className="label">{ui.merchants.movements(m.transaction_count)}</span>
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
                {ui.merchants.openInTransactions}
              </Link>
            </div>
            <div className="field">
              <label htmlFor="m-into">{ui.merchants.mergeInto}</label>
              <select id="m-into" className="input" value={into} onChange={(e) => setInto(e.target.value)}>
                <option value="">{ui.merchants.pick}</option>
                {all
                  .filter((x) => x.id !== m.id)
                  .map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name}
                    </option>
                  ))}
              </select>
            </div>
            {target && (
              <>
                <div className="note-box">{ui.merchants.mergeNote(m.transaction_count, m.name, target.name)}</div>
                <button type="button" className="btn mer-merge" disabled={merge.isPending} onClick={async () =>
                  (await ask({ title: ui.confirm.merge(m.name, target.name), body: ui.confirm.mergeBody(m.name), action: ui.merchants.merge, icon: 'merge' })) &&
                  merge.mutate(undefined, { onSuccess: onClose, onError: fail })
                }>
                  <Merge />
                  {ui.merchants.merge}
                </button>
              </>
            )}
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
  const shown = merchants.filter((m) => matches(m.name, q))
  return (
    <Page
      title={ui.merchants.title}
      phone={{
        primary: { label: ui.merchants.new, onClick: () => open(null) },
        search: (
          <SearchBox placeholder={ui.merchants.search} value={q} onChange={setQ} />
        ),
      }}
      actions={
        <>
          <SearchBox placeholder={ui.merchants.search} value={q} onChange={setQ} />
          <button type="button" className="btn dark" onClick={() => open(null)}>
            <Plus />
            {ui.merchants.new}
          </button>
        </>
      }
    >
      <div className="mer-hd muted">
        <span>{ui.merchants.summary(merchants.length)}</span>
        <span>{ui.merchants.sortByName}</span>
      </div>
      <div className="card mer-card">
        {merchantsQ.isError ? (
          <LoadError error={merchantsQ.error} />
        ) : merchants.length === 0 ? (
          <div className="empty">{ui.merchants.none}</div>
        ) : (
          <table className="mer-table">
            <thead>
              <tr>
                <th />
                <th>{ui.merchants.cols.name}</th>
                <th className="right">{ui.merchants.cols.count}</th>
                <th className="right">{ui.merchants.cols.last}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {shown.map((m) => (
                <tr key={m.id} className={openId === m.id ? 'selected' : ''} onClick={() => open(m)}>
                  <td>
                    <span className="letter">{m.name.charAt(0).toUpperCase()}</span>
                  </td>
                  <td className="mer-name"><button type="button" className="row-open">{m.name}</button></td>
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
