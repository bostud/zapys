// Test fixtures for the sales UI: an in-memory /api/sales behind MSW that
// computes sales with the domain's calculation and checks stock like the API.
import { http, HttpResponse } from 'msw'
import { apiUrl, server } from '../../../test/msw'
import {
  calculate,
  type Discount,
  type DiscountKind,
  NO_DISCOUNT,
  type Sale,
  type SaleInput,
} from '../domain/sale'

type LineSeed = {
  itemId: string
  itemName: string
  quantity: number
  unitPrice: number
  unitCost: number
}

export type SaleSeed = {
  id?: string
  personId?: string
  personName?: string
  soldAt?: string
  status?: 'completed' | 'cancelled'
  lines?: LineSeed[]
  discount?: Partial<Discount> & { kind: DiscountKind }
}

/** What the fake knows of an item in stock (for POST /api/sales). */
export type StockSeed = {
  id: string
  name: string
  quantity: number
  sellPrice: number
  buyPrice: number
}

const currency = 'UAH'
const m = (amount: number) => ({ amount, currency })

export function saleOf(seed: SaleSeed, i = 0): Sale {
  const lines = seed.lines ?? [
    { itemId: 'i1', itemName: 'Крем для рук', quantity: 1, unitPrice: 20000, unitCost: 12000 },
  ]
  const discount = { ...NO_DISCOUNT, ...seed.discount }
  const f = calculate(lines, discount)
  const status = seed.status ?? 'completed'
  return {
    id: seed.id ?? `s${i + 1}`,
    person: { id: seed.personId ?? 'p1', fullName: seed.personName ?? 'Олена Коваль' },
    soldAt: seed.soldAt ?? '2026-05-10T12:00:00+03:00',
    status,
    cancelledAt: status === 'cancelled' ? '2026-05-11T10:00:00+03:00' : null,
    discount: {
      kind: discount.kind,
      percent: discount.kind === 'percent' ? discount.percent : null,
    },
    subtotal: m(f.subtotal),
    discountAmount: m(f.discount),
    final: m(f.final),
    cost: m(f.cost),
    profit: m(f.profit),
    lines: lines.map((l, j) => ({
      itemId: l.itemId,
      itemName: l.itemName,
      quantity: l.quantity,
      unitPrice: m(l.unitPrice),
      unitCost: m(l.unitCost),
      subtotal: m(l.quantity * l.unitPrice),
      final: m(f.lineFinals[j] ?? 0),
      cost: m(l.quantity * l.unitCost),
      profit: m(f.lineProfits[j] ?? 0),
    })),
  }
}

/** Installs an in-memory sales API and returns its state and request log. */
export function fakeSalesApi(seeds: SaleSeed[] = [], { stock = [] as StockSeed[] } = {}) {
  const sales: Sale[] = seeds.map(saleOf)
  const requests: { method: string; url: URL; body?: unknown }[] = []
  let seq = sales.length
  const find = (id: string) => sales.find((s) => s.id === id)
  const notFound = () => HttpResponse.json({ error: { code: 'not_found' } }, { status: 404 })
  const invalid = (fields: { field: string; code: string }[]) =>
    HttpResponse.json(
      { error: { code: 'validation_failed', message: 'x', fields } },
      { status: 422 },
    )

  server.use(
    http.get(apiUrl('/api/sales'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const person = url.searchParams.get('personId')
      const shown = sales
        .filter((s) => !person || s.person.id === person)
        .sort((a, b) => b.soldAt.localeCompare(a.soldAt))
      const done = shown.filter((s) => s.status === 'completed')
      const sum = (f: (s: Sale) => number) => m(done.reduce((n, s) => n + f(s), 0))
      return HttpResponse.json({
        items: shown,
        totals: {
          count: done.length,
          revenue: sum((s) => s.final.amount),
          discount: sum((s) => s.discountAmount.amount),
          cost: sum((s) => s.cost.amount),
          profit: sum((s) => s.profit.amount),
        },
        period: { period: url.searchParams.get('period') ?? 'month', from: '', to: '' },
      })
    }),
    http.post(apiUrl('/api/sales'), async ({ request }) => {
      const body = (await request.json()) as SaleInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      if (!body.personId) return invalid([{ field: 'personId', code: 'required' }])
      if (body.lines.length === 0) return invalid([{ field: 'lines', code: 'required' }])
      const short = body.lines
        .map((l) => ({ l, item: stock.find((s) => s.id === l.itemId) }))
        .filter(({ l, item }) => !item || item.quantity < l.quantity)
        .map(({ l, item }) => ({
          itemId: l.itemId,
          name: item?.name ?? '',
          available: item?.quantity ?? 0,
        }))
      if (short.length > 0)
        return HttpResponse.json(
          { error: { code: 'insufficient_stock', message: 'x', items: short } },
          { status: 409 },
        )
      const d = body.discount
      const sale = saleOf(
        {
          id: `s${++seq}`,
          personId: body.personId,
          soldAt: body.soldAt ?? '2026-05-13T12:00:00+03:00',
          lines: body.lines.map((l) => {
            const item = stock.find((s) => s.id === l.itemId)!
            item.quantity -= l.quantity
            return {
              itemId: l.itemId,
              itemName: item.name,
              quantity: l.quantity,
              unitPrice: l.unitPrice ?? item.sellPrice,
              unitCost: item.buyPrice,
            }
          }),
          discount: {
            kind: d.kind,
            percent: d.percent ?? null,
            amount: d.amount ?? null,
            finalPrice: d.finalPrice ?? null,
          },
        },
        0,
      )
      sales.push(sale)
      return HttpResponse.json(sale, { status: 201 })
    }),
    http.get(apiUrl('/api/sales/:id'), ({ params }) => {
      const s = find(String(params.id))
      return s ? HttpResponse.json(s) : notFound()
    }),
    http.post(apiUrl('/api/sales/:id/cancel'), ({ params, request }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      requests.push({ method: 'POST', url: new URL(request.url) })
      if (s.status === 'cancelled')
        return HttpResponse.json(
          { error: { code: 'sale_cancelled', message: 'x' } },
          { status: 409 },
        )
      s.status = 'cancelled'
      s.cancelledAt = '2026-05-13T12:00:00+03:00'
      return HttpResponse.json(s)
    }),
  )
  return { sales, requests }
}
