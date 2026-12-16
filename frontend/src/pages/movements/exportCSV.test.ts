import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Account, Category, Transaction, Transfer } from '../../api/types'
import { allMovements, movementsCSV } from './exportCSV'

const accounts = [
  { id: 'a1', name: 'Conto corrente' },
  { id: 'a2', name: 'Carta di credito' },
] as Account[]
const categories = [
  { id: 'c1', name: 'Casa', parent_id: null },
  { id: 'c2', name: 'Affitto', parent_id: 'c1' },
  { id: 'c3', name: 'Commissioni', parent_id: null },
] as Category[]

const tx = (extra: Partial<Transaction>) =>
  ({
    id: 't', account_id: 'a1', date: '2026-11-30', amount: -1000, description: '', category_id: null, merchant_name: null, note: '',
    draft: false, transfer_id: null, leg: null, kind: 'expense', ...extra,
  }) as Transaction
const transfer = { id: 'tr1', from_account_id: 'a1', to_account_id: 'a2', amount: 40000, fee: 200, note: 'Saldo carta' } as Transfer

const header = 'Data;Tipo;Conto;Conto di arrivo;Categoria;Sottocategoria;Esercente;Descrizione;Nota;Importo'

describe('movementsCSV (issue #233)', () => {
  it('writes an expense with its category split in two levels', () => {
    const csv = movementsCSV([tx({ category_id: 'c2', merchant_name: 'Pizzeria Il Forno', description: 'Cena', note: 'con amici', amount: -3850 })], accounts, categories, false)
    expect(csv).toBe(`${header}\r\n2026-11-30;Spesa;Conto corrente;;Casa;Affitto;Pizzeria Il Forno;Cena;con amici;-38,50\r\n`)
  })

  it('writes a transfer as one row from → to, and its fee as a row of its own', () => {
    // The server may list the fee first: it still goes under its transfer.
    const rows = [
      tx({ id: 'f', kind: 'transfer', leg: 'fee', transfer_id: 'tr1', amount: -200, category_id: 'c3', transfer }),
      tx({ id: 'o', kind: 'transfer', leg: 'out', transfer_id: 'tr1', amount: -40000, transfer }),
    ]
    const lines = movementsCSV(rows, accounts, categories, false).split('\r\n')
    expect(lines[1]).toBe('2026-11-30;Trasferimento;Conto corrente;Carta di credito;;;;;Saldo carta;400,00')
    expect(lines[2]).toBe('2026-11-30;Commissione;Conto corrente;;Commissioni;;;;;-2,00')
  })

  it('on one account’s list writes the transfer as that account’s leg, with its sign', () => {
    const csv = movementsCSV([tx({ account_id: 'a2', kind: 'transfer', leg: 'in', transfer_id: 'tr1', amount: 40000, transfer })], accounts, categories, true)
    expect(csv.split('\r\n')[1]).toBe('2026-11-30;Trasferimento;Conto corrente;Carta di credito;;;;;Saldo carta;400,00')
    const out = movementsCSV([tx({ kind: 'transfer', leg: 'out', transfer_id: 'tr1', amount: -40000, transfer })], accounts, categories, true)
    expect(out.split('\r\n')[1]).toMatch(/;-400,00$/)
  })

  it('marks a draft and leaves its missing account empty', () => {
    const csv = movementsCSV([tx({ account_id: null, draft: true, kind: 'income', amount: 5000 })], accounts, categories, false)
    expect(csv.split('\r\n')[1]).toBe('2026-11-30;Entrata (bozza);;;;;;;;50,00')
  })

  it('lists the oldest first', () => {
    const csv = movementsCSV([tx({ date: '2026-11-30' }), tx({ date: '2026-11-01' })], accounts, categories, false)
    expect(csv.split('\r\n').slice(1, 3).map((l) => l.slice(0, 10))).toEqual(['2026-11-01', '2026-11-30'])
  })
})

describe('allMovements', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('follows next_cursor until the last page, with the filter on every request', async () => {
    const urls: string[] = []
    const pages = [
      { items: [tx({ id: '1' })], next_cursor: 'c1', totals: {} },
      { items: [tx({ id: '2' })], next_cursor: null, totals: {} },
    ]
    vi.stubGlobal('fetch', vi.fn(async (url: string) => {
      urls.push(url)
      return new Response(JSON.stringify(pages[urls.length - 1]), { status: 200, headers: { 'Content-Type': 'application/json' } })
    }))
    const items = await allMovements({ category: 'c2', from: '2026-01-01', to: '2026-12-31' })
    expect(items.map((t) => t.id)).toEqual(['1', '2'])
    expect(urls).toHaveLength(2)
    expect(urls[0]).toContain('category=c2')
    expect(urls[0]).toContain('limit=200')
    expect(urls[1]).toContain('cursor=c1')
    expect(urls[1]).toContain('category=c2')
  })
})
