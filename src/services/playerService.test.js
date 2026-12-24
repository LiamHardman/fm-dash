import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import protobufClient from '../utils/protobufClient.js'
import playerService, {
  fetchFullPlayerStats,
  fetchManagedSquad,
  fetchPlayerStanding,
  fetchScoutStars,
  fetchTeamData,
} from './playerService'

const status = (code, body = '') => new Response(body, { status: code, statusText: 'Nope' })
const requests = () => fetch.mock.calls.map(([url, options]) => [options?.method || 'GET', url])

describe('playerService', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal('fetch', vi.fn())
    for (const level of ['error', 'warn']) vi.spyOn(console, level).mockImplementation(() => {})
    protobufClient.setProtobufEnabled(false)
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  // Runs the timers between the attempts too.
  const settle = async (promise) => {
    const result = Promise.allSettled([promise])
    await vi.runAllTimersAsync()
    const [{ value, reason }] = await result
    return { value, message: reason?.message, status: reason?.status }
  }

  describe('getPlayersByDatasetId', () => {
    it('sends only the filters in use', async () => {
      fetch.mockResolvedValue(Response.json({ players: [] }))
      await playerService.getPlayersByDatasetId('a b', 'ST', null, { min: 18, max: null })
      const [[, url]] = requests()
      expect(url).toBe('/api/players/a%20b?position=ST&minAge=18')
    })

    it('waits for a dataset that is not there yet', async () => {
      fetch
        .mockResolvedValueOnce(status(404))
        .mockResolvedValueOnce(Response.json({ players: [1] }))
      expect((await settle(playerService.getPlayersByDatasetId('x'))).value).toEqual({
        players: [1],
      })
    })

    it('says which dataset is missing, after a few attempts', async () => {
      fetch.mockImplementation(async () => status(404))
      const { message } = await settle(playerService.getPlayersByDatasetId('x'))
      expect(message).toBe('Player data not found for ID: x.')
      expect(fetch).toHaveBeenCalledTimes(4)
    })

    it('does not repeat other failures', async () => {
      fetch.mockImplementation(async () => status(500))
      const { message } = await settle(playerService.getPlayersByDatasetId('x'))
      expect(message).toBe('HTTP 500: Nope')
      expect(fetch).toHaveBeenCalledTimes(1)
    })
  })

  describe('uploadPlayerFile', () => {
    const form = () => {
      const formData = new FormData()
      formData.append('playerFile', new File(['x'.repeat(2 * 1024 * 1024)], 'squad.csv'))
      return formData
    }

    it('uploads the file', async () => {
      fetch.mockResolvedValue(Response.json({ datasetId: 'new' }))
      expect(await playerService.uploadPlayerFile(form())).toEqual({ datasetId: 'new' })
      expect(requests()).toEqual([['POST', '/api/upload']])
    })

    it('refuses a file over the limit without sending it', async () => {
      const { message, status: code } = await settle(
        playerService.uploadPlayerFile(form(), 1024 * 1024)
      )
      expect(message).toBe('File too large. Maximum size allowed is 1MB.')
      expect(code).toBe(413)
      expect(fetch).not.toHaveBeenCalled()
    })

    it("passes on the server's explanation", async () => {
      fetch.mockResolvedValue(status(400, '{"message":"No players in this file."}'))
      expect((await settle(playerService.uploadPlayerFile(form()))).message).toBe(
        'No players in this file.'
      )
      fetch.mockResolvedValue(status(413, '<html>'))
      expect((await settle(playerService.uploadPlayerFile(form()))).message).toBe('File too large.')
    })

    it('reports progress', async () => {
      const listeners = {}
      const addEventListener = (type, listener) => {
        listeners[type] = listener
      }
      const xhr = {
        upload: { addEventListener },
        addEventListener,
        open: vi.fn(),
        setRequestHeader: vi.fn(),
        send() {
          listeners.progress({ lengthComputable: true, loaded: 1, total: 4 })
          this.status = 200
          this.responseText = '{"datasetId":"new"}'
          listeners.load()
        },
      }
      vi.stubGlobal('XMLHttpRequest', function XHR() {
        return xhr
      })
      const onProgress = vi.fn()
      const response = await playerService.uploadPlayerFile(form(), null, onProgress)
      expect(response.datasetId).toBe('new')
      expect(onProgress).toHaveBeenCalledWith(25)
    })
  })

  it('unpacks data that arrives as a JSON string', async () => {
    const packed = () => Response.json({ data: '{"player":{"uid":7}}' })
    fetch.mockImplementation(async () => packed())
    expect((await fetchFullPlayerStats('ds', 7)).data).toEqual({ player: { uid: 7 } })
    fetch.mockResolvedValue(Response.json({ data: '{broken' }))
    expect((await settle(fetchFullPlayerStats('ds', 7))).message).toContain('Invalid')
  })

  it('escapes the names of teams', async () => {
    fetch.mockResolvedValue(Response.json({ players: [] }))
    await fetchTeamData('ds', 'team', 'Bodø/Glimt', 'Div 1')
    expect(requests()[0][1]).toBe('/api/team-data/ds/team/Bod%C3%B8%2FGlimt?division=Div%201')
  })

  describe('fetchPlayerStanding', () => {
    it('asks for the divisions, and again when the server fails', async () => {
      fetch
        .mockResolvedValueOnce(status(502))
        .mockResolvedValueOnce(Response.json({ divisions: 'Série A' }))
      const { value } = await settle(fetchPlayerStanding('ds', 7, 'Série A'))
      expect(value).toEqual({ divisions: 'Série A' })
      const url = '/api/player-standing/ds/7?divisions=S%C3%A9rie+A'
      expect(requests()).toEqual([
        ['GET', url],
        ['GET', url],
      ])
    })

    it('does not ask again for a player who does not exist', async () => {
      fetch.mockImplementation(async () => status(404))
      expect((await settle(fetchPlayerStanding('ds', 7, 'all'))).status).toBe(404)
      expect(fetch).toHaveBeenCalledTimes(1)
    })
  })

  describe('fetchManagedSquad', () => {
    it('loads the players of the managed club', async () => {
      fetch
        .mockResolvedValueOnce(Response.json({ club: 'Roma', division: 'Serie A' }))
        .mockResolvedValueOnce(Response.json({ players: [{ uid: 1 }], division: 'Serie A' }))
      const { value } = await settle(fetchManagedSquad('ds'))
      expect(value).toEqual({ club: 'Roma', division: 'Serie A', players: [{ uid: 1 }] })
      expect(requests()[1][1]).toBe('/api/team-data/ds/team/Roma?division=Serie%20A')
    })

    it('gives null when no club has been chosen', async () => {
      fetch.mockResolvedValueOnce(status(404))
      expect((await settle(fetchManagedSquad('ds'))).value).toBeNull()
    })
  })

  it('fetchScoutStars asks for a position, and fails without a managed club', async () => {
    fetch.mockResolvedValueOnce(Response.json({ squadStars: 4, divisionStars: 3 }))
    expect(await fetchScoutStars('ds', 7, 'ST')).toEqual({ squadStars: 4, divisionStars: 3 })
    expect(requests()[0][1]).toBe('/api/scout-report-stars/ds?playerUid=7&position=ST')
    fetch.mockResolvedValueOnce(status(400))
    await expect(fetchScoutStars('ds', 7, 'ST')).rejects.toThrow('HTTP 400')
  })
})
