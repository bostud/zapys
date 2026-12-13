// Test fixtures for the storage UI: an in-memory /api/storage behind MSW,
// following the API's rules (values, receipts, write-offs, filters).
import { http, HttpResponse } from 'msw'
import { apiUrl, server } from '../../../test/msw'
import {
  type ItemInput,
  type ItemRow,
  type Movement,
  type ReceiptInput,
  unitCostOf,
  type WriteOffInput,
} from '../domain/item'

type Seed = {
  id?: string
  name?: string
  unit?: string
  quantity?: number
  buyPrice?: number
  sellPrice?: number
  receivedTotal?: number
  archived?: boolean
  sales?: { lastSoldDate?: string | null; sold?: number; profit?: number }
}

type Stored = {
  id: string
  name: string
  unit: string
  quantity: number
  buyPrice: number
  sellPrice: number
  receivedTotal: number
  archived: boolean
  sales: { lastSoldDate: string | null; sold: number; profit: number }
  movements: Movement[]
}

/** Installs an in-memory storage API and returns its state and request log. */
export function fakeStorageApi(initial: Seed[] = [], { salesProfit = 0 } = {}) {
  const currency = 'UAH'
  const m = (amount: number) => ({ amount, currency })
  const items: Stored[] = initial.map((s, i) => ({
    id: s.id ?? `i${i + 1}`,
    name: s.name ?? `Товар ${i + 1}`,
    unit: s.unit ?? 'шт',
    quantity: s.quantity ?? 0,
    buyPrice: s.buyPrice ?? 10000,
    sellPrice: s.sellPrice ?? 15000,
    receivedTotal: s.receivedTotal ?? s.quantity ?? 0,
    archived: s.archived ?? false,
    sales: {
      lastSoldDate: s.sales?.lastSoldDate ?? null,
      sold: s.sales?.sold ?? 0,
      profit: s.sales?.profit ?? 0,
    },
    movements: [],
  }))
  const requests: { method: string; url: URL; body?: unknown }[] = []
  let seq = items.length
  let moveSeq = 0

  const key = (name: string) => name.trim().toLowerCase()
  const find = (id: string) => items.find((s) => s.id === id)
  const notFound = () => HttpResponse.json({ error: { code: 'not_found' } }, { status: 404 })
  const invalid = (fields: { field: string; code: string }[], message = 'x') =>
    HttpResponse.json({ error: { code: 'validation_failed', message, fields } }, { status: 422 })

  const toItem = (s: Stored) => ({
    id: s.id,
    name: s.name,
    unit: s.unit,
    quantity: s.quantity,
    buyPrice: m(s.buyPrice),
    sellPrice: m(s.sellPrice),
    unitProfit: m(s.sellPrice - s.buyPrice),
    stockCost: m(s.quantity * s.buyPrice),
    stockValue: m(s.quantity * s.sellPrice),
    stockProfit: m(s.quantity * (s.sellPrice - s.buyPrice)),
    receivedTotal: s.receivedTotal,
    archived: s.archived,
    createdAt: '2026-05-01T10:00:00Z',
  })
  const toRow = (s: Stored): ItemRow => ({
    ...toItem(s),
    sales: { ...s.sales, profit: m(s.sales.profit) },
  })

  function move(s: Stored, mv: Omit<Movement, 'id' | 'occurredAt' | 'saleId'>) {
    s.movements.unshift({
      ...mv,
      id: `m${++moveSeq}`,
      saleId: null,
      occurredAt: `2026-05-13T1${moveSeq % 10}:00:00+03:00`,
    })
  }

  function taken(name: string, self?: string) {
    const other = items.find((s) => s.id !== self && key(s.name) === key(name))
    return other
      ? HttpResponse.json(
          { error: { code: 'item_name_taken', message: 'x', id: other.id } },
          { status: 409 },
        )
      : null
  }

  server.use(
    http.get(apiUrl('/api/storage/items'), ({ request }) => {
      const url = new URL(request.url)
      requests.push({ method: 'GET', url })
      const q = (url.searchParams.get('q') ?? '').trim().toLowerCase()
      const filter = url.searchParams.get('filter') ?? 'all'
      const shown = items
        .filter((s) => !q || s.name.toLowerCase().includes(q))
        .filter((s) =>
          filter === 'archived'
            ? s.archived
            : !s.archived &&
              (filter === 'in_stock'
                ? s.quantity > 0
                : filter === 'out_of_stock'
                  ? s.quantity === 0
                  : true),
        )
        .sort((a, b) => a.name.localeCompare(b.name, 'uk'))
      const active = items.filter((s) => !s.archived)
      const sum = (f: (s: Stored) => number) => m(active.reduce((n, s) => n + f(s), 0))
      const period = url.searchParams.get('period') ?? 'month'
      return HttpResponse.json({
        items: shown.map(toRow),
        totals: {
          stockCost: sum((s) => s.quantity * s.buyPrice),
          stockValue: sum((s) => s.quantity * s.sellPrice),
          stockProfit: sum((s) => s.quantity * (s.sellPrice - s.buyPrice)),
          salesProfit: m(salesProfit),
        },
        period: { period, from: '2026-05-01T00:00:00+03:00', to: '2026-06-01T00:00:00+03:00' },
      })
    }),
    http.post(apiUrl('/api/storage/items'), async ({ request }) => {
      const body = (await request.json()) as ItemInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      if (!body.name?.trim()) return invalid([{ field: 'name', code: 'required' }])
      const dup = taken(body.name)
      if (dup) return dup
      const s: Stored = {
        id: `i${++seq}`,
        name: body.name.trim(),
        unit: body.unit?.trim() || 'шт',
        quantity: body.quantity ?? 0,
        buyPrice: body.buyPrice,
        sellPrice: body.sellPrice,
        receivedTotal: body.quantity ?? 0,
        archived: false,
        sales: { lastSoldDate: null, sold: 0, profit: 0 },
        movements: [],
      }
      if (s.quantity > 0)
        move(s, {
          kind: 'receipt',
          quantity: s.quantity,
          unitCost: m(s.buyPrice),
          totalCost: m(s.buyPrice * s.quantity),
          reason: null,
          comment: null,
        })
      items.push(s)
      return HttpResponse.json(toItem(s), { status: 201 })
    }),
    http.get(apiUrl('/api/storage/items/:id'), ({ params }) => {
      const s = find(String(params.id))
      return s ? HttpResponse.json(toItem(s)) : notFound()
    }),
    http.patch(apiUrl('/api/storage/items/:id'), async ({ params, request }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      const body = (await request.json()) as Partial<ItemInput>
      requests.push({ method: 'PATCH', url: new URL(request.url), body })
      if ('quantity' in body) return invalid([{ field: 'quantity', code: 'read_only' }])
      if (body.name !== undefined) {
        const dup = taken(body.name, s.id)
        if (dup) return dup
        s.name = body.name.trim()
      }
      if (body.unit !== undefined) s.unit = body.unit.trim() || 'шт'
      if (body.buyPrice !== undefined) s.buyPrice = body.buyPrice
      if (body.sellPrice !== undefined) s.sellPrice = body.sellPrice
      return HttpResponse.json(toItem(s))
    }),
    http.post(apiUrl('/api/storage/items/:id/receipts'), async ({ params, request }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      const body = (await request.json()) as ReceiptInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      if (!(body.quantity > 0)) return invalid([{ field: 'quantity', code: 'invalid' }])
      const unit =
        body.unitCost ??
        (body.totalCost !== undefined ? unitCostOf(body.totalCost, body.quantity)! : null)
      const total = body.totalCost ?? (unit !== null ? unit * body.quantity : null)
      s.quantity += body.quantity
      s.receivedTotal += body.quantity
      if (unit !== null) s.buyPrice = unit
      move(s, {
        kind: 'receipt',
        quantity: body.quantity,
        unitCost: unit !== null ? m(unit) : null,
        totalCost: total !== null ? m(total) : null,
        reason: null,
        comment: null,
      })
      return HttpResponse.json(toItem(s), { status: 201 })
    }),
    http.post(apiUrl('/api/storage/items/:id/write-offs'), async ({ params, request }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      const body = (await request.json()) as WriteOffInput
      requests.push({ method: 'POST', url: new URL(request.url), body })
      if (body.reason === 'other' && !body.comment?.trim())
        return invalid([{ field: 'comment', code: 'required' }])
      if (body.quantity > s.quantity)
        return HttpResponse.json(
          { error: { code: 'insufficient_stock', message: 'x' } },
          { status: 409 },
        )
      s.quantity -= body.quantity
      move(s, {
        kind: 'write_off',
        quantity: -body.quantity,
        unitCost: null,
        totalCost: null,
        reason: body.reason,
        comment: body.comment?.trim() || null,
      })
      return HttpResponse.json(toItem(s), { status: 201 })
    }),
    http.post(apiUrl('/api/storage/items/:id/:action'), ({ params, request }) => {
      const s = find(String(params.id))
      if (!s) return notFound()
      requests.push({ method: 'POST', url: new URL(request.url) })
      s.archived = params.action === 'archive'
      return HttpResponse.json(toItem(s))
    }),
    http.get(apiUrl('/api/storage/items/:id/movements'), ({ params }) => {
      const s = find(String(params.id))
      return s ? HttpResponse.json({ items: s.movements }) : notFound()
    }),
  )
  return { items, requests }
}
