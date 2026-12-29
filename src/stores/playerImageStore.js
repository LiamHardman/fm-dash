import { defineStore } from 'pinia'
import { shallowReactive } from 'vue'
import { fetchPlayerImageList, playerImageUrl } from '../services/playerImageService'

// Someone else may add an image to a shared Dataset, so a list this old is read again.
const MAX_AGE_MS = 60_000

const newer = (a, b) => (Date.parse(a.generatedAt) >= Date.parse(b.generatedAt) ? a : b)

/**
 * The dynamic images that the server has, by Dataset and then player. Every card reads it, so a
 * page or an export of many cards asks the server once.
 */
export const usePlayerImageStore = defineStore('playerImage', () => {
  // `${datasetId}/${playerUid}` -> { datasetId, playerUid, generatedAt }. The image's own
  // datasetId differs from the key's when it is carried over from an earlier import.
  const images = shallowReactive(new Map())
  const lists = new Map() // datasetId -> { request, loadedAt }

  const keyOf = (datasetId, uid) => `${datasetId}/${uid}`

  /** Adds an image of a player of datasetId, unless a newer one is known. */
  function add(datasetId, image) {
    if (!image) return
    const key = keyOf(datasetId, image.playerUid)
    const known = images.get(key)
    images.set(key, known ? newer(image, known) : image)
  }

  /** Reads the Dataset's list if needed. Never rejects: without it, cards show the usual faces. */
  function load(datasetId) {
    const list = lists.get(datasetId)
    if (list && (!list.loadedAt || Date.now() - list.loadedAt < MAX_AGE_MS)) return list.request
    const entry = { request: null, loadedAt: 0 }
    entry.request = fetchPlayerImageList(datasetId)
      .then((found) => {
        for (const image of found) add(datasetId, image)
        entry.loadedAt = Date.now()
      })
      .catch((error) => {
        console.warn('Could not read which players have a dynamic image:', error)
        lists.delete(datasetId) // the next card tries again
      })
    lists.set(datasetId, entry)
    return entry.request
  }

  const urlOf = (datasetId, uid) => playerImageUrl(images.get(keyOf(datasetId, uid)))

  return { add, load, urlOf }
})
