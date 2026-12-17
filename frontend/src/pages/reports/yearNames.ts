import { useAccounts, useBudgets, useCategories, useMerchants, useSeries } from '../../api/queries'
import { ui } from '../../i18n'

/** The names the review's ids stand for: categories, merchants, series,
 * accounts and budgets, archived ones included. */
export function useYearNames() {
  const categories = useCategories().data ?? []
  const merchants = useMerchants().data ?? []
  const series = useSeries().data ?? []
  const accounts = [...(useAccounts().data ?? []), ...(useAccounts(true).data ?? [])]
  const budgets = [...(useBudgets().data ?? []), ...(useBudgets(true).data ?? [])]
  const budgetOf = (id: string) => budgets.find((b) => b.id === id)
  return {
    categories,
    merchants,
    categoryName: (id: string | null) => categories.find((c) => c.id === id)?.name ?? ui.tx.uncategorised,
    merchantName: (id: string) => merchants.find((m) => m.id === id)?.name ?? '',
    accountName: (id: string) => accounts.find((a) => a.id === id)?.name ?? '',
    seriesName: (id: string) => {
      const s = series.find((x) => x.id === id)
      if (!s) return ui.form.transfer
      return s.description || merchants.find((m) => m.id === s.merchant_id)?.name || (s.kind === 'transfer' ? ui.form.transfer : ui.tx.uncategorised)
    },
    budgetName: (id: string) => categories.find((c) => c.id === budgetOf(id)?.category_id)?.name ?? '',
    budgetPeriod: (id: string) => budgetOf(id)?.period ?? 'custom',
  }
}
