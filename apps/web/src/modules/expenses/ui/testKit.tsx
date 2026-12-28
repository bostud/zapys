// Test fixtures for the expenses UI: an in-memory /api/expenses behind MSW
// that filters, orders and pages like the API.
import { http, HttpResponse } from 'msw'
import { apiUrl, server } from '../../../test/msw'
import type { Expense, ExpenseInput } from '../domain/expense'

export type ExpenseSeed = { id?: string; spentOn: string; amount: number; purpose: string }

const uah = (amount: number) => ({ amount, currency: 'UAH' })

/** Installs an in-memory expenses API and returns its state and request log. */
export function fakeExpensesApi(seeds: ExpenseSeed[] = [], { today = '2026-05-14' } = {}) {
  let seq = 0
  const make = (s: ExpenseSeed): Expense => ({
    id: s.id ?? `e${++seq}`,
    spentOn: s.spentOn,
    amount: uah(s.amount),
    purpose: s.purpose,
  })
  const expenses = seeds.map(make)
  const requests: { method: string; url: URL; body?: unknown }[] = []
  const notFound = () => HttpResponse.json({ error: { code: 'not_found' } }, { status: 404 })
  const check = (b: Partial<ExpenseInput>) => {
    const fields: { field: string; code: string }[] = []
    if (b.spentOn !== undefined && b.spentOn > today)
      fields.push({ field: 'spentOn', code: 'future' })
    if (b.amount !== undefined && b.amount <= 0)
      fields.push({ field: 'amount', code: 'not_positive' })
    if (b.purpose !== undefined && !b.purpose.trim())
      fields.push({ field: 'purpose', code: 'required' })
    return fields.length > 0
      ? HttpResponse.json({ error: { code: 'validation_failed', fields } }, { status: 422 })
      : null
  }

  server.use(
    http.get(apiUrl('/api/expenses'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const p = url.searchParams
      const [from, to, min, max] = ['from', 'to', 'minAmount', 'maxAmount'].map((k) => p.get(k))
      const q = (p.get('q') ?? '').toLowerCase()
      const found = expenses
        .filter(
          (e) =>
            (!from || e.spentOn >= from) &&
            (!to || e.spentOn <= to) &&
            (!min || e.amount.amount >= Number(min)) &&
            (!max || e.amount.amount <= Number(max)) &&
            e.purpose.toLowerCase().includes(q),
        )
        .sort((a, b) => b.spentOn.localeCompare(a.spentOn))
      const page = Number(p.get('page') ?? 1)
      return HttpResponse.json({
        items: found.slice((page - 1) * 20, page * 20),
        total: found.length,
        totalAmount: uah(found.reduce((n, e) => n + e.amount.amount, 0)),
        page,
        pageSize: 20,
      })
    }),
    http.post(apiUrl('/api/expenses'), async ({ request }) => {
      const body = (await request.json()) as ExpenseInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      const bad = check(body)
      if (bad) return bad
      const e = make(body)
      expenses.unshift(e)
      return HttpResponse.json(e, { status: 201 })
    }),
    http.get(apiUrl('/api/expenses/:id'), ({ params }) => {
      const e = expenses.find((x) => x.id === params.id)
      return e ? HttpResponse.json(e) : notFound()
    }),
    http.patch(apiUrl('/api/expenses/:id'), async ({ params, request }) => {
      const e = expenses.find((x) => x.id === params.id)
      if (!e) return notFound()
      const body = (await request.json()) as ExpenseInput
      requests.push({ method: 'PATCH', url: new URL(request.url), body })
      const bad = check(body)
      if (bad) return bad
      Object.assign(e, { spentOn: body.spentOn, purpose: body.purpose, amount: uah(body.amount) })
      return HttpResponse.json(e)
    }),
    http.delete(apiUrl('/api/expenses/:id'), ({ params, request }) => {
      const i = expenses.findIndex((x) => x.id === params.id)
      if (i < 0) return notFound()
      requests.push({ method: 'DELETE', url: new URL(request.url) })
      expenses.splice(i, 1)
      return new HttpResponse(null, { status: 204 })
    }),
  )
  return { expenses, requests }
}
