import { runExportJob } from '../cards/export-pool.mjs'
import { zipPngs } from './squadCardExport'

/** Zips [{ name, blob }] into a ZIP Blob, on a worker if there is one. */
export async function zipCards(files) {
  try {
    return await runExportJob({ type: 'zip', files })
  } catch {
    const entries = await Promise.all(
      files.map(async ({ name, blob }) => ({
        name,
        data: new Uint8Array(await blob.arrayBuffer()),
      }))
    )
    return new Blob([zipPngs(entries)], { type: 'application/zip' })
  }
}
