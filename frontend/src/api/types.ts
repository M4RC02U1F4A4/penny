// Names for the shapes of the API, from the generated OpenAPI types.
import type { components, paths } from './schema'

type S = components['schemas']

/** The JSON body of a GET's 200 response. */
type Ok<P extends keyof paths> = paths[P] extends { get: { responses: { 200: { content: { 'application/json': infer J } } } } } ? J : never
/** The element type of an array the schema leaves optional. */
type Elem<T> = NonNullable<T> extends (infer E)[] ? E : never
/** The JSON body of a request. */
type Body<P extends keyof paths, M extends 'post' | 'patch'> =
  paths[P] extends Record<M, { requestBody: { content: { 'application/json': infer J } } }> ? J : never

export type User = S['User']
export type NewUser = Body<'/users', 'post'>
export type UserUpdate = Body<'/users/{id}', 'patch'>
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
export type Budget = S['Budget']
export type BudgetInput = S['BudgetInput']
export type BudgetStatus = S['BudgetStatus']
export type BudgetEvent = S['Event']
/** A savings goal with its figures (issue #237). */
export type Goal = S['Goal']
export type GoalInput = S['GoalInput']
export type GoalMove = S['GoalMove']
export type Split = S['Split']
export type SplitInput = S['SplitInput']
export type EventInput = S['EventInput']
export type OwedShare = S['OwedShare']
export type OwedInput = S['OwedInput']
export type OwedList = S['OwedList']
/** An open share with its expense (GET /owed). */
export type OwedItem = OwedList['items'][number]

export type SankeyNode = Elem<Ok<'/reports/cashflow'>['nodes']>
export type SankeyLink = Elem<Ok<'/reports/cashflow'>['links']>
export type Point = Elem<Ok<'/reports/net-worth'>['items']>
/** Cash: change over |start|; investment: return of the period. */
export type AccountValue = Elem<Ok<'/reports/net-worth'>['accounts']>
export type MonthSummary = Elem<Ok<'/reports/summary'>['months']>
/** GET /reports/year (issue #235). */
export type YearReview = S['YearReview']
export type YearsReview = S['YearsReview']

export interface Page<T> {
  items: T[]
  next_cursor: string | null
}

// The schema leaves every field of the shapes below optional, so they are
// written out with what the server always sends.

export interface TransactionPage extends Page<Transaction> {
  totals: { count: number; income: number; expenses: number }
}

export interface Cashflow {
  from: string
  to: string
  summary: Summary
  nodes: SankeyNode[]
  links: SankeyLink[]
}

/** GET /reports/movements (issue #180): positive cents, totals net of
 * refunds; count, largest, median and sizes count single movements. */
export interface MovementReport {
  from: string
  to: string
  kind: 'expenses' | 'income'
  total: number
  count: number
  active_days: number
  days: { date: string; total: number }[]
  months: { start: string; total: number }[]
  weekdays: number[]
  merchants: { merchant_id: string | null; total: number; count: number }[]
  categories: { category_id: string | null; total: number }[]
  sizes: { up_to: number | null; count: number }[]
  largest: { transaction_id: string; date: string; amount: number; merchant_id: string | null; description: string } | null
  median: number | null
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
  /** The part of net_paid_in that is cashback (issue #118). */
  cashback: number
}

export interface AccountReturn {
  account_id: string
  years: YearReturn[]
  total: { net_paid_in: number; value: number; gain: number; return_bp: number | null; fees: number; cashback: number }
}
