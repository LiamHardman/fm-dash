// Draws, compresses and zips cards off the main thread (see cards/export-pool.mjs).
import { drawCard } from '../cards/draw-card.mjs'
import { cardExtension } from '../cards/image-format.mjs'
import { encodePng } from '../cards/png-encode.mjs'
import { zipCardImages } from '../utils/squadCardExport'

async function encodeCard(context, format, quality) {
  const { canvas } = context
  if (format !== 'png') {
    const type = `image/${format}`
    const blob = await canvas.convertToBlob({ type, quality: quality / 100 })
    // Browsers that cannot write a format return their own PNG, which is larger than ours.
    if (blob.type === type) return blob
  }
  return encodePng(context.getImageData(0, 0, canvas.width, canvas.height))
}

const jobs = {
  card: async ({ scene, format, quality }) => encodeCard(await drawCard(scene), format, quality),
  zip: async ({ files }) => {
    const entries = []
    for (const { name, blob } of files) {
      const data = new Uint8Array(await blob.arrayBuffer())
      entries.push({ name, data, extension: cardExtension(blob) })
    }
    return new Blob([zipCardImages(entries)], { type: 'application/zip' })
  },
}

self.onmessage = async ({ data }) => {
  try {
    self.postMessage({ id: data.id, blob: await jobs[data.type](data) })
  } catch (error) {
    self.postMessage({ id: data.id, error: error?.message || 'The card export failed.' })
  }
}
