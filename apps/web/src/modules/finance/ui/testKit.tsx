// Test fixtures for the finance UI: /api/finance behind MSW, computed from
// operations and the expenses of the fake expenses API.
import { http, HttpResponse } from 'msw'
import { apiUrl, server } from '../../../test/msw'
import type { Expense } from '../../expenses/domain/expense'
import type { Bucket, IncomeOperation } from '../domain/finance'

const uah = (amount: number) => ({ amount, currency: 'UAH' })
const DAY = 24 * 60 * 60 * 1000

/** Installs the fake API and returns the URLs it was asked for. */
export function fakeFinanceApi(income: IncomeOperation[], expenses: Expense[]) {
  const requests: URL[] = []
  const sum = (list: { amount: { amount: number } }[]) =>
    uah(list.reduce((n, x) => n + x.amount.amount, 0))

  server.use(
    http.get(apiUrl('/api/finance/summary'), ({ request }) => {
      const url = new URL(request.url)
      requests.push(url)
      const from = url.searchParams.get('from')!
      const to = url.searchParams.get('to')!
      const buckets: Bucket[] = []
      for (let t = Date.parse(from); t <= Date.parse(to); t += DAY) {
        const date = new Date(t).toISOString().slice(0, 10)
        buckets.push({
          from: date,
          to: date,
          income: sum(income.filter((o) => o.at.startsWith(date))),
          expense: sum(expenses.filter((e) => e.spentOn === date)),
        })
      }
      const total = (k: 'income' | 'expense') => sum(buckets.map((b) => ({ amount: b[k] })))
      return HttpResponse.json({
        from,
        to,
        unit: 'day',
        buckets,
        totals: { income: total('income'), expense: total('expense') },
      })
    }),
    http.get(apiUrl('/api/finance/income'), ({ request }) => {
      const url = new URL(request.url)
      requests.push(url)
      const { from, to, page } = Object.fromEntries(url.searchParams) as Record<string, string>
      const found = income.filter((o) => o.at.slice(0, 10) >= from! && o.at.slice(0, 10) <= to!)
      const n = Number(page ?? 1)
      return HttpResponse.json({
        items: found.slice((n - 1) * 20, n * 20),
        total: found.length,
        page: n,
        pageSize: 20,
      })
    }),
  )
  return { requests }
}
