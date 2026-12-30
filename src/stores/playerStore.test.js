import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// Mock the logger at the top level to avoid import.meta.env issues
vi.mock('../utils/logger.js', () => ({
  default: {
    log: vi.fn(),
    info: vi.fn(),
    warn: vi.fn(),
    error: vi.fn(),
    debug: vi.fn(),
  },
  logger: {
    log: vi.fn(),
    info: vi.fn(),
    warn: vi.fn(),
    error: vi.fn(),
    debug: vi.fn(),
  },
  storeLogger: {
    log: vi.fn(),
    info: vi.fn(),
    warn: vi.fn(),
    error: vi.fn(),
    debug: vi.fn(),
  },
}))

// Mock the playerService
vi.mock('../services/playerService.js', () => ({
  default: {
    uploadPlayerFile: vi.fn(),
    getAvailableRoles: vi.fn(),
    getClientStatus: vi.fn(),
    setProtobufEnabled: vi.fn(),
  },
}))

vi.mock('../services/datasetPlayers.js', () => ({ fetchDatasetSummary: vi.fn() }))

// Mock the performance tracker
vi.mock('../utils/performance.js', () => ({
  PerformanceTracker: class {
    checkpoint() {}
    finish() {}
  },
}))

// Mock protobufClient
vi.mock('../utils/protobufClient.js', () => ({
  default: {
    isSupported: vi.fn(() => true),
    setEnabled: vi.fn(),
    isEnabled: vi.fn(() => true),
  },
}))

describe('playerStore', () => {
  let store
  let playerService
  let fetchDatasetSummary

  beforeEach(async () => {
    // Create a fresh pinia instance for each test
    setActivePinia(createPinia())

    // Reset mocks
    vi.resetAllMocks()

    // Mock sessionStorage
    vi.spyOn(window.sessionStorage, 'getItem').mockImplementation((key) => {
      if (key === 'currentDatasetId') return '123'
      if (key === 'detectedCurrencySymbol') return '€'
      return null
    })
    vi.spyOn(window.sessionStorage, 'setItem').mockImplementation(() => {})
    vi.spyOn(window.sessionStorage, 'removeItem').mockImplementation(() => {})

    // Dynamically import the store to ensure mocks are in place
    const { usePlayerStore } = await import('./playerStore')
    store = usePlayerStore()

    // Get the mocked playerService
    const playerServiceModule = await import('../services/playerService.js')
    playerService = playerServiceModule.default
    ;({ fetchDatasetSummary } = await import('../services/datasetPlayers.js'))
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  describe('openDataset', () => {
    const summary = (fields) => ({
      playerCount: 1,
      currencySymbol: '$',
      clubs: ['Ajax'],
      ...fields,
    })
    // Answers in the order the test wants.
    const later = () => {
      const answers = []
      fetchDatasetSummary.mockImplementation(
        () => new Promise((resolve, reject) => answers.push({ resolve, reject }))
      )
      return answers
    }

    it('loads what the Dataset has, once', async () => {
      fetchDatasetSummary.mockResolvedValue(summary())
      await Promise.all([store.openDataset('one'), store.openDataset('one')])
      await store.openDataset('one')
      expect(fetchDatasetSummary).toHaveBeenCalledTimes(1)
      expect(store.uniqueClubs).toEqual(['Ajax'])
      expect(store.detectedCurrencySymbol).toBe('$')
      expect([store.currentDatasetId, store.loading]).toEqual(['one', false])
    })

    it('keeps the Dataset that was opened last, whichever answers first', async () => {
      const answers = later()
      const old = store.openDataset('old')
      const latest = store.openDataset('new')
      answers[1].resolve(summary({ clubs: ['New'] }))
      await latest
      answers[0].reject(new Error('offline'))
      await old.catch(() => {})
      expect([store.currentDatasetId, store.error]).toEqual(['new', ''])
      expect(store.uniqueClubs).toEqual(['New'])
    })

    it('can be tried again after a failure', async () => {
      fetchDatasetSummary.mockRejectedValueOnce(new Error('offline'))
      await expect(store.openDataset('one')).rejects.toThrow('offline')
      expect(store.error).toContain('offline')
      fetchDatasetSummary.mockResolvedValue(summary())
      await store.openDataset('one')
      expect([store.summary.playerCount, store.error]).toEqual([1, ''])
    })

    it('forgets the summary with the Dataset', async () => {
      fetchDatasetSummary.mockResolvedValue(summary())
      await store.openDataset('one')
      store.setCurrentDatasetId('two')
      expect(store.summary).toBeNull()
      expect(store.uniqueClubs).toEqual([])
      expect(store.currentDatasetId).toBe('two')
    })

    it('refreshes the open Dataset, and tells the pages', async () => {
      fetchDatasetSummary.mockResolvedValue(summary())
      await store.refreshDataset()
      expect(fetchDatasetSummary).not.toHaveBeenCalled() // none is open
      await store.openDataset('one')
      fetchDatasetSummary.mockResolvedValue(summary({ playerCount: 2 }))
      const { revision } = store
      await store.refreshDataset()
      expect(store.summary.playerCount).toBe(2)
      expect(store.revision).toBe(revision + 1)
    })

    it('does not keep the state from before a refresh', async () => {
      const answers = later()
      const first = store.openDataset('one')
      const refresh = store.refreshDataset()
      answers[0].resolve(summary({ playerCount: 1 }))
      await first
      expect(store.summary).toBeNull()
      answers[1].resolve(summary({ playerCount: 2 }))
      await refresh
      expect(store.summary.playerCount).toBe(2)
    })

    it('gives the transfer range a width', async () => {
      const range = async (minTransferValue, maxTransferValue) => {
        fetchDatasetSummary.mockResolvedValue(summary({ minTransferValue, maxTransferValue }))
        await store.openDataset(`${minTransferValue}-${maxTransferValue}`)
        return store.datasetTransferValueRange
      }
      expect(await range(0, 9e7)).toEqual({ min: 0, max: 9e7 })
      expect(await range(5000, 5000)).toEqual({ min: 5000, max: 55000 })
    })
  })

  it('uploads without asking for the players back', async () => {
    playerService.uploadPlayerFile.mockResolvedValue({ datasetId: 'new', playerCount: 9 })
    playerService.getAvailableRoles.mockResolvedValue(['A'])
    fetchDatasetSummary.mockResolvedValue({ playerCount: 9, clubs: [] })
    const form = new FormData()
    await store.uploadPlayerFile(form)
    expect(form.get('echo')).toBe('none')
    expect(fetchDatasetSummary).toHaveBeenCalledWith('new')
    expect([store.currentDatasetId, store.summary.playerCount]).toEqual(['new', 9])
  })

  describe('fetchAllAvailableRoles', () => {
    it('should handle protobuf responses', async () => {
      // Mock a protobuf response
      const protobufResponse = {
        roles: ['Advanced Forward', 'Complete Forward', 'Target Man'],
        _protobuf: {
          format: 'protobuf',
          payloadSize: 500,
        },
      }

      playerService.getAvailableRoles.mockResolvedValue(protobufResponse)

      await store.fetchAllAvailableRoles(true)

      // Check that roles were processed correctly
      expect(store.allAvailableRoles.length).toBe(3)
      expect(store.allAvailableRoles[0]).toBe('Advanced Forward')

      // Check that protobuf metrics were updated
      expect(store.protobufMetrics.requestCount).toBe(1)
      expect(store.protobufMetrics.averagePayloadSize).toBe(500)
    })

    it('asks again for a dataset of another game', async () => {
      playerService.getAvailableRoles.mockImplementation(async (datasetId) => [
        `role of ${datasetId}`,
      ])
      for (const datasetId of ['fm24', 'fm27', 'fm27']) {
        store.setCurrentDatasetId(datasetId)
        await store.fetchAllAvailableRoles()
        expect(store.allAvailableRoles).toEqual([`role of ${datasetId}`])
      }
      expect(playerService.getAvailableRoles).toHaveBeenCalledTimes(2)
    })

    it('should handle legacy JSON responses', async () => {
      // Mock a legacy JSON response (array directly)
      const legacyResponse = ['Advanced Forward', 'Complete Forward', 'Target Man']

      playerService.getAvailableRoles.mockResolvedValue(legacyResponse)

      await store.fetchAllAvailableRoles(true)

      // Check that roles were processed correctly
      expect(store.allAvailableRoles.length).toBe(3)
      expect(store.allAvailableRoles[0]).toBe('Advanced Forward')
    })
  })

  describe('protobuf utilities', () => {
    it('should toggle protobuf support', () => {
      store.setProtobufEnabled(false)

      expect(playerService.setProtobufEnabled).toHaveBeenCalledWith(false)
    })

    it('should get protobuf status', () => {
      playerService.getClientStatus.mockReturnValue({
        protobufSupported: true,
        protobufEnabled: true,
        serverSupportsProtobuf: true,
      })

      const status = store.getProtobufStatus()

      expect(status.protobufSupported).toBe(true)
      expect(status.protobufEnabled).toBe(true)
      expect(status.serverSupportsProtobuf).toBe(true)
      expect(status.metrics).toBeDefined()
    })
  })
})
