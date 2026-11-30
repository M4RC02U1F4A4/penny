// Names for the shapes of the API, from the generated OpenAPI types.
import type { components } from './schema'

type S = components['schemas']

export type User = S['User']
export type Token = S['Token']
export type Account = S['Account']
export type AccountInput = S['AccountInput']
export type Valuation = S['Valuation']
export type Category = S['Category']
export type CategoryInput = S['CategoryInput']
export type Merchant = S['Merchant']
export type Transaction = S['Transaction']
export type TransactionInput = S['TransactionInput']
export type Transfer = S['Transfer']
export type TransferInput = S['TransferInput']
export type Series = S['Series']
export type SeriesInput = S['SeriesInput']
export type Occurrence = S['Occurrence']
export type Summary = S['Summary']
export type Problem = S['Problem']

export interface Page<T> {
  items: T[]
  next_cursor: string | null
}

export interface TransactionPage extends Page<Transaction> {
  totals: { count: number; income: number; expenses: number }
}

export interface SankeyNode {
  id: string
  kind: 'income_leaf' | 'from_savings' | 'from_investments' | 'income_total' | 'expense_group' | 'investments' | 'invested' | 'investment_fees' | 'left_over' | 'expense_leaf'
  leaf?: 'category' | 'other_of_parent' | 'uncategorised'
  category_id: string | null
  parent_id: string | null
  column: number
  value: number
}

export interface SankeyLink {
  source: string
  target: string
  value: number
}

export interface Cashflow {
  from: string
  to: string
  summary: Summary
  nodes: SankeyNode[]
  links: SankeyLink[]
}

export interface CategoryRow {
  category_id: string | null
  parent_id: string | null
  net: number
  own: number
  out: number
  in: number
  buckets: { start: string; net: number }[]
}

export interface Point {
  date: string
  value: number
  cash?: number
  investment?: number
}

export interface AccountValue {
  account_id: string
  start: number
  end: number
  /** Cash: change over |start|; investment: return of the period. */
  change_bp: number | null
}

export interface MonthSummary {
  start: string
  summary: Summary
}

export interface YearReturn {
  year: number
  from: string
  to: string
  start_value: number
  net_paid_in: number
  end_value: number
  gain: number
  return_bp: number | null
  fees: number
  last_valuation: string | null
}

export interface AccountReturn {
  account_id: string
  years: YearReturn[]
  total: { net_paid_in: number; value: number; gain: number; return_bp: number | null; fees: number }
}
