// Data hooks. Every write invalidates everything but the caller: the data
// of one person is small, and stale totals are worse than a refetch.
import { useEffect, useRef } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type MutateOptions, type QueryClient } from '@tanstack/react-query'
import { systemCategoryName } from '../i18n'
import { setTimeZone } from '../lib/dates'
import { showError } from '../lib/notice'
import { makeUserTracker } from '../lib/session'
import { shownVersion } from '../lib/version'
import { del, get, patch, post, qs } from './client'
import type {
  Account,
  AccountInput,
  AccountReturn,
  Cashflow,
  Category,
  CategoryInput,
  CategoryRow,
  MovementReport,
  Merchant,
  NewUser,
  Occurrence,
  MonthSummary,
  YearReview,
  YearsReview,
  Point,
  AccountValue,
  Budget,
  BudgetInput,
  BudgetStatus,
  BudgetEvent,
  Goal,
  GoalInput,
  GoalMove,
  EventInput,
  OwedList,
  OwedShare,
  Split,
  SplitInput,
  Series,
  SeriesInput,
  Summary,
  Token,
  Transaction,
  TransactionInput,
  TransactionPage,
  Transfer,
  TransferInput,
  User,
  UserUpdate,
  Valuation,
} from './types'

export interface Period {
  from: string
  to: string
}

/** The user this tab shows (issue #218). */
const userChanged = makeUserTracker()

// retryOnMount: false, or a /me that failed without an answer (offline, or
// the server down) would loop: every component that reads it asks again on
// mount, the query goes back to pending, App draws nothing and unmounts
// them, the request fails, they mount again. It is asked again when the
// connection comes back (issue #129).
export const useMe = () => {
  const qc = useQueryClient()
  return useQuery({
    queryKey: ['me'],
    // Another user signed in on this browser: the previous one's data goes
    // before the new answer draws anything.
    queryFn: () =>
      get<User>('/me').then((u) => {
        if (userChanged(u.id)) dropUserData(qc)
        return u
      }),
    retry: false,
    retryOnMount: false,
    staleTime: 60_000,
  })
}

/** The queries that belong to the session, not to the user's data. */
const sessionQuery = (key: readonly unknown[]) => key[0] === 'me' || key[0] === 'auth-config'

/** Drops every cached piece of a user's data, so whoever signs in next on
 * this browser never sees it, not even for a moment. */
export function dropUserData(qc: QueryClient): void {
  qc.removeQueries({ predicate: (q) => !sessionQuery(q.queryKey) })
}

export const useAuthConfig = () =>
  useQuery({
    queryKey: ['auth-config'],
    queryFn: () =>
      get<{ registration: 'first_user' | 'open' | 'closed'; time_zone?: string; version?: string }>('/auth/config').then((c) => {
        setTimeZone(c.time_zone)
        return c
      }),
  })

/** The running server's version as shown next to the logo, or null. */
export const useVersion = () => shownVersion(useAuthConfig().data?.version)

export const useAccounts = (archived = false) =>
  useQuery({ queryKey: ['accounts', archived], queryFn: () => get<{ items: Account[] }>('/accounts' + qs({ archived })).then((r) => r.items) })

/** The opening date of the oldest account, archived ones included. */
export function useFirstOpening(): string | undefined {
  return useAccounts(true).data?.reduce<string | undefined>((m, a) => (!m || a.opening_date < m ? a.opening_date : m), undefined)
}

/** The categories the server creates carry the name of the language they
 * were made in: they show in the interface's (issue #154). */
export function withSystemNames<C extends { name: string; system_key?: string | null }>(items: C[]): C[] {
  return items.map((c) => {
    const name = systemCategoryName(c.system_key)
    return name ? { ...c, name } : c
  })
}

export const useCategories = () =>
  useQuery({ queryKey: ['categories'], queryFn: () => get<{ items: Category[] }>('/categories').then((r) => r.items), select: (items) => withSystemNames(items) })

export const useMerchants = () =>
  useQuery({ queryKey: ['merchants'], queryFn: () => get<{ items: Merchant[] }>('/merchants').then((r) => r.items) })

export const useValuations = (accountId: string | undefined) =>
  useQuery({
    queryKey: ['valuations', accountId],
    enabled: !!accountId,
    queryFn: () => get<{ items: Valuation[] }>(`/accounts/${encodeURIComponent(accountId!)}/valuations`).then((r) => r.items),
  })

export interface TransactionFilter {
  account?: string
  category?: string
  merchant?: string
  from?: string
  to?: string
  needs_review?: boolean
  draft?: boolean
  kind?: string
  q?: string
  cashback?: boolean
  event?: string
  /** Cents, on the amount without sign (issue #181). */
  amount_min?: number
  amount_max?: number
  origin?: '' | 'recurring' | 'manual'
  only?: '' | 'cashback' | 'refunds'
}

/** A filtered list of movements, by pages; enabled false sends nothing. */
export const useTransactions = (f: TransactionFilter, limit = 50, enabled = true) =>
  useInfiniteQuery({
    queryKey: ['transactions', f, limit],
    enabled,
    initialPageParam: '',
    queryFn: ({ pageParam }) => get<TransactionPage>('/transactions' + qs({ ...f, limit, cursor: pageParam })),
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  })

/** Every movement of a filter, page after page: null until all are here,
 * so a sum is never shown from part of them (issue #220). */
export function useAllTransactions(f: TransactionFilter, enabled: boolean): Transaction[] | null {
  const q = useTransactions(f, 200, enabled)
  const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = q
  const pages = q.data?.pages.length ?? 0
  useEffect(() => {
    // One that fails waits for the next refresh of the data (issue #248).
    if (hasNextPage && !isFetchingNextPage && !isFetchNextPageError) void fetchNextPage()
  }, [hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage, pages])
  return !q.data || hasNextPage ? null : q.data.pages.flatMap((p) => p.items)
}

/** The money paid into or taken out of an investment account between two
 * days: its transfer legs and capital flows; its other movements are part
 * of the gain. Null until all are here. */
export function useCapitalFlows(account: string, from: string | undefined, to: string | undefined, enabled: boolean): Transaction[] | null {
  return useAllTransactions({ account, from, to }, enabled)?.filter((t) => t.transfer_id !== null || t.capital_flow) ?? null
}

export const useReviewCount = () =>
  useQuery({
    queryKey: ['transactions', 'review-count'],
    queryFn: () => get<TransactionPage>('/transactions' + qs({ needs_review: true, limit: 1 })).then((r) => r.totals.count),
  })

export const useSeries = () =>
  useQuery({ queryKey: ['recurring'], queryFn: () => get<{ items: Series[] }>('/recurring').then((r) => r.items) })

export const useOccurrences = (seriesId: string | undefined, from?: string, to?: string) =>
  useQuery({
    queryKey: ['occurrences', seriesId, from, to],
    enabled: !!seriesId,
    queryFn: () => get<{ items: Occurrence[] }>(`/recurring/${encodeURIComponent(seriesId!)}/occurrences` + qs({ from, to })).then((r) => r.items),
  })

export const useSummary = (p: Period) =>
  useQuery({ queryKey: ['reports', 'summary', p], queryFn: () => get<{ summary: Summary }>('/reports/summary' + qs({ ...p })).then((r) => r.summary) })

export const useCashflow = (p: Period) =>
  useQuery({ queryKey: ['reports', 'cashflow', p], queryFn: () => get<Cashflow>('/reports/cashflow' + qs({ ...p })) })

export const useCategoryReport = (p: Period, by?: 'month' | 'year') =>
  useQuery({
    queryKey: ['reports', 'categories', p, by],
    queryFn: () => get<{ items: CategoryRow[] }>('/reports/categories' + qs({ ...p, by })).then((r) => r.items),
  })

/** The movements report of a period with the list's filters (issue #180). */
export interface MovementFilter {
  kind?: 'expenses' | 'income'
  account?: string
  category?: string
  merchant?: string
  event?: string
  amount_min?: number
  amount_max?: number
  origin?: '' | 'recurring' | 'manual'
}
export const useMovementReport = (p: Period, f: MovementFilter, enabled = true) =>
  useQuery({
    queryKey: ['reports', 'movements', p, f],
    queryFn: () => get<MovementReport>('/reports/movements' + qs({ ...p, ...f })),
    enabled,
  })

export const useNetWorth = (p: Period, account?: string, enabled = true) =>
  useQuery({
    queryKey: ['reports', 'net-worth', p, account],
    enabled,
    queryFn: () => get<{ items: Point[] }>('/reports/net-worth' + qs({ ...p, account })).then((r) => r.items),
  })

/** The year in review (issue #235): year is "2026". */
export const useYearReview = (year: string) =>
  useQuery({ queryKey: ['reports', 'year', year], queryFn: () => get<YearReview>('/reports/year' + qs({ year })) })

/** The years from–to side by side (issue #272). */
export const useYearsReview = ({ from, to }: { from: number; to: number }, enabled = true) =>
  useQuery({ queryKey: ['reports', 'years', from, to], queryFn: () => get<YearsReview>('/reports/years' + qs({ from: String(from), to: String(to) })), enabled })

export const useInvestments = () =>
  useQuery({
    queryKey: ['reports', 'investments'],
    queryFn: () => get<{ today: string; items: AccountReturn[]; all: AccountReturn }>('/reports/investments'),
  })

export const useBudgets = (archived = false) =>
  useQuery({ queryKey: ['budgets', archived], queryFn: () => get<{ items: Budget[] }>('/budgets' + qs({ archived })).then((r) => r.items) })

/** Every budget over its period that contains a month ("2026-12"), the
 * current one when month is undefined (issue #135). */
export const useBudgetReport = (month?: string) =>
  useQuery({
    queryKey: ['reports', 'budgets', month],
    queryFn: () => get<{ month: string; items: BudgetStatus[] }>('/reports/budgets' + qs({ month })).then((r) => r.items),
  })

export interface BudgetSuggestion {
  periods: { from: string; to: string; spent: number }[]
  average: number
  min: number
  max: number
  suggested: number
}

/** What a category spent in the last periods, for a new budget (issue #138). */
export const useBudgetSuggestion = (category: string, period: string) =>
  useQuery({
    queryKey: ['reports', 'budget-suggestion', category, period],
    enabled: !!category && period !== 'custom',
    queryFn: () => get<{ suggestion: BudgetSuggestion | null }>('/reports/budgets/suggestion' + qs({ category, period })).then((r) => r.suggestion),
  })

/** A budget's last periods, oldest first (issue #138). */
export const useBudgetHistory = (id: string | undefined) =>
  useQuery({
    queryKey: ['reports', 'budget-history', id],
    enabled: !!id,
    queryFn: () => get<{ items: BudgetStatus[] }>(`/budgets/${encodeURIComponent(id!)}/history`).then((r) => r.items),
  })

/** The open shares others owe back, with the names already used (issue #200). */
export const useOwed = () => useQuery({ queryKey: ['owed'], queryFn: () => get<OwedList>('/owed') })

export const useEvents = (archived = false) =>
  useQuery({ queryKey: ['events', archived], queryFn: () => get<{ items: BudgetEvent[] }>('/events' + qs({ archived })).then((r) => r.items) })

/** Savings goals (issue #237): the archived ones too when asked, or the
 * pots of one account. */
export const useGoals = (f: { archived?: boolean; account?: string } = {}) =>
  useQuery({ queryKey: ['goals', f], queryFn: () => get<{ items: Goal[] }>('/goals' + qs(f)).then((r) => r.items) })

export const useEvent = (id: string | undefined) =>
  useQuery({ queryKey: ['events', 'one', id], enabled: !!id, queryFn: () => get<BudgetEvent>(`/events/${encodeURIComponent(id!)}`) })

export const useTokens = () => useQuery({ queryKey: ['tokens'], queryFn: () => get<{ items: Token[] }>('/tokens').then((r) => r.items) })

export const useUsers = (enabled: boolean) =>
  useQuery({ queryKey: ['users'], enabled, queryFn: () => get<{ items: User[] }>('/users').then((r) => r.items) })

export const useRegistration = (enabled: boolean) =>
  useQuery({ queryKey: ['registration'], enabled, queryFn: () => get<{ open: boolean }>('/settings/registration') })

/** A mutation that refreshes the data afterwards, after a failure too: a
 * write in steps may have gone part of the way (issue #219). A call that
 * does not handle its error (no onError) gets it shown by the error
 * notice. The onSuccess of a call comes after the refresh, and only if its
 * component is still there; `done` comes before, whatever happens: for a
 * deletion that leaves the page it empties (issue #257). */
export function useWrite<TIn, TOut>(fn: (input: TIn) => Promise<TOut>, done?: () => void) {
  const qc = useQueryClient()
  const handled = useRef(false)
  const m = useMutation({
    mutationFn: fn,
    onSuccess: () => done?.(),
    onSettled: () => qc.invalidateQueries({ predicate: (q) => !sessionQuery(q.queryKey) }),
    onError: (e) => {
      if (!handled.current) showError(e)
    },
  })
  const mutate = (input: TIn, opts?: MutateOptions<TOut, Error, TIn>) => {
    handled.current = !!opts?.onError
    m.mutate(input, opts)
  }
  return { ...m, mutate }
}

/** The body of a PATCH, with the id of what it changes. */
type WithId<T> = { id: string } & T

export const writes = {
  createTransaction: (body: TransactionInput) => post<Transaction>('/transactions', body),
  updateTransaction: ({ id, ...body }: WithId<TransactionInput>) => patch<Transaction>(`/transactions/${id}`, body),
  deleteTransaction: (id: string) => del(`/transactions/${id}`),
  createSplit: (body: SplitInput) => post<Split>('/splits', body),
  updateSplit: ({ id, ...body }: WithId<SplitInput>) => patch<Split>(`/splits/${id}`, body),
  deleteSplit: (id: string) => del(`/splits/${id}`),
  receiveOwed: (body: { ids: string[]; account_id: string; date: string; amount?: number }) => post<{ items: Transaction[] }>('/owed/receive', body),
  linkOwed: ({ id, transaction_id }: { id: string; transaction_id: string }) => post<Transaction>(`/owed/${id}/link`, { transaction_id }),
  forgiveOwed: (id: string) => post<OwedShare>(`/owed/${id}/forgive`, {}),
  createTransfer: (body: TransferInput) => post<Transfer>('/transfers', body),
  updateTransfer: ({ id, ...body }: WithId<TransferInput>) => patch<Transfer>(`/transfers/${id}`, body),
  deleteTransfer: (id: string) => del(`/transfers/${id}`),
  createAccount: (body: AccountInput) => post<Account>('/accounts', body),
  updateAccount: ({ id, ...body }: WithId<AccountInput>) => patch<Account>(`/accounts/${id}`, body),
  createValuation: ({ account, ...body }: { account: string; date: string; value: number }) => post<Valuation>(`/accounts/${account}/valuations`, body),
  createCategory: (body: CategoryInput) => post<Category>('/categories', body),
  updateCategory: ({ id, ...body }: WithId<CategoryInput>) => patch<Category>(`/categories/${id}`, body),
  deleteCategory: ({ id, move_to }: { id: string; move_to: string | null }) => post<void>(`/categories/${id}/delete`, { move_to }),
  deleteMerchant: (id: string) => del(`/merchants/${id}`),
  createSeries: (body: SeriesInput) => post<Series>('/recurring', body),
  updateSeries: ({ id, ...body }: WithId<SeriesInput>) => patch<Series>(`/recurring/${id}`, body),
  createBudget: (body: BudgetInput) => post<Budget>('/budgets', body),
  updateBudget: ({ id, ...body }: WithId<BudgetInput>) => patch<Budget>(`/budgets/${id}`, body),
  deleteBudget: (id: string) => del(`/budgets/${id}`),
  createEvent: (body: EventInput) => post<BudgetEvent>('/events', body),
  updateEvent: ({ id, ...body }: WithId<EventInput>) => patch<BudgetEvent>(`/events/${id}`, body),
  deleteEvent: (id: string) => del(`/events/${id}`),
  addToEvent: ({ id, ids }: { id: string; ids: string[] }) => post<void>(`/events/${id}/transactions`, { ids }),
  createGoal: (body: GoalInput) => post<Goal>('/goals', body),
  updateGoal: ({ id, ...body }: WithId<GoalInput>) => patch<Goal>(`/goals/${id}`, body),
  deleteGoal: (id: string) => del(`/goals/${id}`),
  moveGoal: ({ id, ...body }: { id: string; date: string; amount: number }) => post<GoalMove>(`/goals/${id}/moves`, body),
  createToken: (body: { name: string; scope: Token['scope'] }) => post<Token & { token: string }>('/tokens', body),
  deleteToken: (id: string) => del(`/tokens/${id}`),
  createUser: (body: NewUser) => post<User>('/users', body),
  updateUser: ({ id, ...body }: WithId<UserUpdate>) => patch<User>(`/users/${id}`, body),
  deleteUser: (id: string) => del(`/users/${id}`),
  setRegistration: (open: boolean) => patch<{ open: boolean }>('/settings/registration', { open }),
}

export const useSummaryMonths = (p: Period) =>
  useQuery({
    queryKey: ['reports', 'summary-months', p],
    queryFn: () => get<{ summary: Summary; months: MonthSummary[] }>('/reports/summary' + qs({ ...p, by: 'month' })),
  })

/** Each account's change over the last 30 days (issue #17), by account id. */
export const useAccountChanges = (today: string, from: string) =>
  useQuery({
    queryKey: ['reports', 'account-changes', from, today],
    queryFn: () =>
      get<{ accounts: AccountValue[] }>('/reports/net-worth' + qs({ from, to: today })).then(
        (r) => new Map(r.accounts.map((a) => [a.account_id, a.change_bp])),
      ),
  })

export const useNetWorthFull = (p: Period) =>
  useQuery({
    queryKey: ['reports', 'net-worth-full', p],
    queryFn: () => get<{ items: Point[]; accounts: AccountValue[] }>('/reports/net-worth' + qs({ ...p })),
  })
