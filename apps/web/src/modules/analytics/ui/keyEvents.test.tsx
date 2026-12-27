// Key events from the mutation hooks (usage-analytics spec «Ключові події»):
// one event after the server confirms a creation, nothing for edits, other
// actions or failures.
import { QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import type { ReactNode } from 'react'
import { describe, expect, it } from 'vitest'
import { useCreateRecord, useRecordAction, useUpdateRecord } from '../../calendar/ui/queries'
import { useSavePerson, useSetArchived as useSetPersonArchived } from '../../people/ui/queries'
import { useCancelSale, useCreateSale } from '../../sales/ui/queries'
import { useSaveService, useSetActive } from '../../services/ui/queries'
import {
  useReceive,
  useSaveItem,
  useSetArchived as useSetItemArchived,
  useWriteOff,
} from '../../storage/ui/queries'
import { createQueryClient } from '../../../shared/api/queryClient'
import { fakeAnalytics } from '../../../test/fakeAnalytics'
import { apiUrl, server } from '../../../test/msw'
import type { AnalyticsEvent } from '../application/ports'
import { AnalyticsProvider } from './AnalyticsProvider'

type Mutation = { mutateAsync: (input: never) => Promise<unknown> }

function answer(status: number) {
  server.use(
    http.all(apiUrl('/api/*'), () =>
      status < 300
        ? HttpResponse.json({ id: 'x1', name: 'Олена Коваль' }, { status })
        : HttpResponse.json({ error: 'nope' }, { status }),
    ),
  )
}

async function run(useHook: () => Mutation, input: unknown) {
  const analytics = fakeAnalytics('granted')
  const client = createQueryClient({ retry: false })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <AnalyticsProvider analytics={analytics}>{children}</AnalyticsProvider>
    </QueryClientProvider>
  )
  const { result } = renderHook(useHook, { wrapper })
  await act(() => result.current.mutateAsync(input as never).catch(() => undefined))
  return analytics.event.mock.calls
}

const person = { name: 'Олена Коваль', phone: '+380671234567' }
const created: [string, () => Mutation, unknown, AnalyticsEvent][] = [
  [
    'useCreateRecord',
    () => useCreateRecord(),
    { personId: 'p1', serviceId: 's1' },
    'record_created',
  ],
  ['useCreateSale', () => useCreateSale(), { personId: 'p1', items: [] }, 'sale_created'],
  ['useSavePerson()', () => useSavePerson(), person, 'person_created'],
  ['useSaveService()', () => useSaveService(), { name: 'Манікюр' }, 'service_created'],
  ['useSaveItem()', () => useSaveItem(), { name: 'Гель' }, 'storage_item_created'],
]

describe.each(created)('%s', (_, useHook, input, event) => {
  it(`sends ${event} once the server confirms`, async () => {
    answer(201)
    expect(await run(useHook, input)).toEqual([[event]])
  })

  it.each([422, 500])(`sends nothing when the server answers %i`, async (status) => {
    answer(status)
    expect(await run(useHook, input)).toEqual([])
  })
})

const preview = { id: 'r1', startsAt: '2026-05-15T10:00:00+03:00' }
const notCreated: [string, () => Mutation, unknown][] = [
  ['useSavePerson(id)', () => useSavePerson('p1'), person],
  ['useSaveService(id)', () => useSaveService('s1'), { name: 'Манікюр' }],
  ['useSaveItem(id)', () => useSaveItem('i1'), { name: 'Гель' }],
  ['useUpdateRecord', () => useUpdateRecord('r1'), { input: {}, preview }],
  ['useRecordAction', () => useRecordAction('r1'), 'cancel'],
  ['useCancelSale', () => useCancelSale('s1'), undefined],
  ['people useSetArchived', () => useSetPersonArchived('p1'), true],
  ['storage useSetArchived', () => useSetItemArchived('i1'), true],
  ['useSetActive', () => useSetActive('s1'), false],
  ['useReceive', () => useReceive('i1'), { quantity: 1 }],
  ['useWriteOff', () => useWriteOff('i1'), { quantity: 1 }],
]

describe('edits and other actions', () => {
  it.each(notCreated)('%s sends no event', async (_, useHook, input) => {
    answer(200)
    expect(await run(useHook, input)).toEqual([])
  })
})
