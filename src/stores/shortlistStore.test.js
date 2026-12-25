import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useShortlistStore } from './shortlistStore'

const service = vi.hoisted(() => ({ document: null, save: vi.fn() }))
vi.mock('../services/shortlistService', () => ({
  default: {
    state: {},
    defaultDocument: () => ({ version: 1, lists: [{ id: 'default', name: 'Mine', items: [] }] }),
    load: async () => service.document,
    save: service.save,
  },
}))

const striker = { uid: 1, transferValueAmount: 26_000_000, wageAmount: 90_000 }
const list = (extra = {}) => ({ id: 'default', name: 'Mine', items: [], ...extra })

describe('shortlistStore', () => {
  let store
  beforeEach(() => {
    setActivePinia(createPinia())
    service.save.mockReset().mockResolvedValue()
    service.document = { version: 1, lists: [list()] }
    store = useShortlistStore()
  })

  it('plans a new target at their value and wage, in the currency of the save', async () => {
    expect(await store.addPlayer('ds', striker, '£')).toBe(true)
    expect(store.activeList.currency).toBe('GBP')
    expect(store.activeList.items[0]).toMatchObject({ targetFee: 26_000_000, targetWage: 90_000 })
    expect(store.findItem('ds', { UID: '1' })).toBe(store.activeList.items[0])
    expect(await store.addPlayer('ds', striker, '£')).toBe(false)
  })

  it('has the wage for the period of the list', async () => {
    service.document.lists = [list({ wagePeriod: 'year' })]
    await store.addPlayer('ds', striker, '$')
    expect(store.activeList.items[0].targetWage).toBe(4_680_000)
  })

  it('leaves amounts empty rather than mixing currencies', async () => {
    service.document.lists = [list({ currency: 'EUR' })]
    await store.addPlayer('ds', striker, '£')
    expect(store.activeList.currency).toBe('EUR')
    expect(store.activeList.items[0]).toMatchObject({ targetFee: 0, targetWage: 0 })
  })

  it('keeps the currency once amounts are planned in it', async () => {
    await store.addPlayer('ds', striker, '$')
    await store.addPlayer('ds', { ...striker, uid: 2 }, '£')
    expect(store.activeList.currency).toBe('USD')
    expect(store.activeList.items[1].targetFee).toBe(0)
  })

  it('fills targets that were added before amounts were', async () => {
    await store.addPlayer('ds', { uid: 1 })
    const [item] = store.activeList.items
    expect(item.targetFee).toBe(0)
    await store.fillAmounts([{ item, player: striker, currencySymbol: '£' }])
    expect(store.activeList.currency).toBe('GBP')
    expect(item).toMatchObject({ targetFee: 26_000_000, targetWage: 90_000 })
  })
})
