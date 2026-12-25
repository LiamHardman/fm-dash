import { defineStore } from 'pinia'
import { Notify } from 'quasar'
import { computed, ref } from 'vue'
import shortlistService from '../services/shortlistService'
import { adoptCurrency, currentAmounts } from '../utils/shortlistAmounts'

const makeID = () => {
  if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID()
  return `shortlist-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

export const useShortlistStore = defineStore('shortlist', () => {
  const document = ref(shortlistService.defaultDocument())
  const activeListId = ref('default')
  const loading = ref(false)
  const loaded = ref(false)
  let loadPromise = null
  const activeList = computed(
    () =>
      document.value.lists.find((list) => list.id === activeListId.value) || document.value.lists[0]
  )

  const normalize = (value) => {
    if (!value || value.version !== 1 || !Array.isArray(value.lists) || !value.lists.length) {
      return shortlistService.defaultDocument()
    }
    return {
      ...value,
      lists: value.lists.map((list) => ({
        ...list,
        currency: list.currency || 'USD',
        wagePeriod: list.wagePeriod || 'week',
        items: (list.items || []).map((item) => ({ ...item, tags: item.tags || [] })),
        scenarios: list.scenarios || [],
      })),
    }
  }

  const load = async () => {
    if (loaded.value) return
    if (loadPromise) return loadPromise
    loading.value = true
    loadPromise = (async () => {
      try {
        document.value = normalize(await shortlistService.load())
        if (!document.value.lists.some((list) => list.id === activeListId.value)) {
          activeListId.value = document.value.lists[0].id
        }
        loaded.value = true
      } finally {
        loading.value = false
        loadPromise = null
      }
    })()
    return loadPromise
  }

  const save = async () => {
    try {
      await shortlistService.save(document.value)
      return true
    } catch (error) {
      console.error('Shortlist save failed:', error)
      Notify.create({
        type: 'negative',
        message: shortlistService.state.localDurable
          ? 'Could not save Shortlists. A local draft is retained.'
          : 'Could not save Shortlists. Keep this page open to retain your edits.',
      })
      return false
    }
  }

  const createList = async (name) => {
    if (!loaded.value) await load()
    const list = {
      id: makeID(),
      name: name.trim(),
      currency: 'USD',
      wagePeriod: 'week',
      items: [],
      scenarios: [],
    }
    document.value.lists.push(list)
    activeListId.value = list.id
    await save()
  }

  const renameActiveList = async (name) => {
    if (!loaded.value) await load()
    if (!activeList.value || !name.trim()) return
    activeList.value.name = name.trim()
    await save()
  }

  const deleteActiveList = async () => {
    if (!loaded.value) await load()
    if (!activeList.value || document.value.lists.length === 1) return false
    document.value.lists = document.value.lists.filter((list) => list.id !== activeListId.value)
    activeListId.value = document.value.lists[0].id
    await save()
    return true
  }

  const findItem = (datasetId, player) => {
    const playerUid = Number(player?.uid ?? player?.UID)
    return activeList.value?.items.find(
      (item) =>
        item.playerRef.datasetId === datasetId && Number(item.playerRef.playerUid) === playerUid
    )
  }

  /**
   * Adds a player to the active list, planned at their current value and wage.
   * @param {string} datasetId
   * @param {Object} player
   * @param {string} [currencySymbol] what the player's value and wage are in. Without it, or in a
   *   list planned in another currency, the amounts start empty.
   * @returns {Promise<boolean>} false when the player could not be added or already was
   */
  const addPlayer = async (datasetId, player, currencySymbol) => {
    if (!loaded.value) await load()
    const playerUid = Number(player?.uid ?? player?.UID)
    if (!activeList.value || !datasetId || !Number.isFinite(playerUid) || playerUid <= 0)
      return false
    if (findItem(datasetId, player)) return false
    adoptCurrency(activeList.value, currencySymbol)
    activeList.value.items.push({
      playerRef: { datasetId, playerUid },
      status: 'watching',
      priority: 'medium',
      tags: [],
      notes: '',
      targetFee: 0,
      targetWage: 0,
      ...currentAmounts(player, currencySymbol, activeList.value),
    })
    await save()
    return true
  }

  /** Gives targets without a fee or wage the player's current one. */
  const fillAmounts = async (entries) => {
    const list = activeList.value
    if (!list) return
    for (const { item, player, currencySymbol } of entries) {
      if (!player) continue
      adoptCurrency(list, currencySymbol)
      const amounts = currentAmounts(player, currencySymbol, list)
      if (!item.targetFee && amounts.targetFee) item.targetFee = amounts.targetFee
      if (!item.targetWage && amounts.targetWage) item.targetWage = amounts.targetWage
    }
    await save()
  }

  const removeItem = async (item) => {
    if (!activeList.value) return
    activeList.value.items = activeList.value.items.filter((candidate) => candidate !== item)
    await save()
  }

  const updateItem = async (item, patch) => {
    Object.assign(item, patch)
    await save()
  }

  return {
    document,
    sync: shortlistService.state,
    retry: () => shortlistService.retry(),
    resolveConflict: async (choice) => {
      document.value = normalize(await shortlistService.resolveConflict(choice))
      if (!document.value.lists.some((list) => list.id === activeListId.value)) {
        activeListId.value = document.value.lists[0].id
      }
    },
    replaceDocument: async (value) => {
      if (!loaded.value) await load()
      document.value = normalize(value)
      return save()
    },
    updatePlanning: async (patch) => {
      if (!loaded.value) await load()
      Object.assign(activeList.value, patch)
      return save()
    },
    activeListId,
    activeList,
    loading,
    loaded,
    load,
    createList,
    renameActiveList,
    deleteActiveList,
    findItem,
    addPlayer,
    fillAmounts,
    removeItem,
    updateItem,
  }
})
