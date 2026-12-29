import { flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSaveImportStore } from './saveImportStore'

vi.mock('quasar', async (original) => ({ ...(await original()), Notify: { create: vi.fn() } }))
vi.mock('../services/playerService.js', () => ({
  default: { getConfig: async () => ({ maxUploadSizeBytes: 1e9 }) },
}))
vi.mock('../utils/managedClubImport.js', () => ({ setManagedClubIfAbsent: vi.fn() }))

const json = (body, status = 200) => ({ ok: status < 400, status, json: async () => body })

describe('career history state of a save import', () => {
  let store
  let worker
  let finishPut
  let posted
  const router = { currentRoute: { value: { name: 'my-team', params: {} } }, push: vi.fn() }

  beforeEach(async () => {
    setActivePinia(createPinia())
    vi.stubGlobal(
      'Worker',
      class {
        constructor() {
          worker = this
        }
        postMessage(message) {
          posted = message
        }
        terminate() {}
      }
    )
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url, options) => {
        if (options?.method === 'PUT') {
          return new Promise((resolve) => {
            finishPut = resolve
          })
        }
        if (!String(url).endsWith('/api/upload')) return json({})
        return options.body.get('importPhase') === 'squad'
          ? json({ datasetId: 'ds', replaceToken: 'r' })
          : json({ datasetId: 'ds', playerCount: 2, careerHistoryToken: 't' })
      })
    )
    store = useSaveImportStore()
    await store.start(new File(['x'], 'a.fm'), router)
    worker.onmessage({ data: { type: 'squad', csv: 'x', rows: 1, managedClub: {} } })
    await flushPromises()
  })
  afterEach(() => {
    store.cancel()
    vi.unstubAllGlobals()
  })

  const send = async (data) => {
    worker.onmessage({ data })
    await flushPromises()
  }
  const finishPlayers = () =>
    send({ type: 'players', csv: new Blob(['x']), summary: { players: 2 }, stages: {} })
  const finishParsing = async (career) => {
    await finishPlayers()
    if (career) await send({ type: 'career', teamOnly: false, career })
    await send({ type: 'end', warnings: [] })
  }
  const puts = () => fetch.mock.calls.filter(([, options]) => options?.method === 'PUT')

  const warnsOnLeaving = () =>
    !window.dispatchEvent(new Event('beforeunload', { cancelable: true }))

  it('uploads the league tables with the players', async () => {
    const leagueTables = { version: 1, leagues: [] }
    const data = { summary: { players: 2 }, stages: {}, leagueTables }
    await send({ type: 'players', csv: new Blob(['x']), ...data })
    const uploads = fetch.mock.calls.filter(([url]) => String(url).endsWith('/api/upload'))
    expect(uploads.map(([, { body }]) => body.get('leagueTables'))).toEqual([
      null,
      JSON.stringify(leagueTables),
    ])
  })

  it('is pending from the squad until its own upload lands', async () => {
    expect(store.careerHistory.ds).toBe('pending')
    await finishParsing(new Blob(['c']))
    expect(store.status).toBe('done')
    expect(store.careerHistory.ds).toBe('pending')
    expect(warnsOnLeaving()).toBe(true)
    finishPut(json({ players: 2 }, 201))
    await flushPromises()
    expect(store.careerHistory.ds).toBe('ready')
    expect(warnsOnLeaving()).toBe(false)
  })

  it('fails when the upload is refused', async () => {
    await finishParsing(new Blob(['c']))
    finishPut(json({ message: 'no' }, 400))
    await flushPromises()
    expect(store.careerHistory.ds).toBe('failed')
  })

  it('fails when the import stops after the squad', async () => {
    worker.onmessage({ data: { type: 'error', message: 'broken' } })
    expect(store.careerHistory.ds).toBe('failed')
  })

  it('fails when the import is cancelled after the squad', () => {
    store.cancel()
    expect(store.careerHistory.ds).toBe('failed')
  })

  it("has the team's careers first, then everyone's with the token of the first answer", async () => {
    expect(posted).toMatchObject({ topPercent: 100, careerScope: 'all' })
    // The team's careers can be read before the table is uploaded: they wait for it.
    await send({ type: 'career', teamOnly: true, career: new Blob(['t']) })
    expect(puts()).toHaveLength(0)
    await finishPlayers()
    expect(store.status).toBe('done')
    expect(puts()).toHaveLength(1)
    await send({ type: 'career', teamOnly: false, career: new Blob(['a']) })
    await send({ type: 'end', warnings: [] })
    expect(puts()).toHaveLength(1)

    finishPut(json({ players: 1, careerHistoryToken: 't2' }, 201))
    await flushPromises()
    expect(store.careerHistory.ds).toBe('team')
    expect(warnsOnLeaving()).toBe(true)
    expect(puts()[1][1].headers['X-Career-History-Token']).toBe('t2')
    finishPut(json({ players: 2 }, 201))
    await flushPromises()
    expect(store.careerHistory.ds).toBe('ready')
    expect(warnsOnLeaving()).toBe(false)
  })

  it('keeps the players when the worker breaks while reading careers', async () => {
    await finishPlayers()
    await send({ type: 'error', message: 'out of memory' })
    expect(store.status).toBe('done')
    expect(store.careerHistory.ds).toBe('failed')
    expect(warnsOnLeaving()).toBe(false)
  })

  it('gives up on the careers of one import when another starts', async () => {
    await finishPlayers()
    expect(store.careerHistory.ds).toBe('pending')
    await store.start(new File(['x'], 'b.fm'), router, { topPercent: 10, careerScope: 'team' })
    await flushPromises()
    expect(store.careerHistory.ds).toBe('failed')
    expect(posted).toMatchObject({ topPercent: 10, careerScope: 'team' })
  })

  it('is no longer pending when the save has none', async () => {
    await finishParsing(undefined)
    expect(store.careerHistory.ds).toBeUndefined()
    expect(warnsOnLeaving()).toBe(false)
  })
})
