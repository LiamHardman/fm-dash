// Draws, compresses and zips cards off the main thread (see cards/export-pool.mjs).
import { drawCard } from '../cards/draw-card.mjs'
import { encodePng } from '../cards/png-encode.mjs'
import { zipPngs } from '../utils/squadCardExport'

const jobs = {
  card: async ({ scene }) => encodePng(await drawCard(scene)),
  zip: async ({ files }) => {
    const entries = []
    for (const { name, blob } of files) {
      entries.push({ name, data: new Uint8Array(await blob.arrayBuffer()) })
    }
    return new Blob([zipPngs(entries)], { type: 'application/zip' })
  },
}

self.onmessage = async ({ data }) => {
  try {
    self.postMessage({ id: data.id, blob: await jobs[data.type](data) })
  } catch (error) {
    self.postMessage({ id: data.id, error: error?.message || 'The card export failed.' })
  }
}
