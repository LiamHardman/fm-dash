// Parses an FM27 .fm save off the main thread and turns it into an FM-style CSV that
// /api/upload ingests. The save itself never leaves the browser.
//
// in:  { file: File }
// out: { type: 'progress', stage, current?, total? }
//      { type: 'squad', csv: string, rows, managedClub, saveName?, build, gameDate? }
//        the managed club's players (no season stats), before the rest is decoded; not sent
//        when the save's managed club can't be resolved
//      { type: 'done', csv: Blob (gzipped CSV), career?: Blob (gzipped career-history JSON),
//        summary, stages }
//      { type: 'error', message, kind?, stages }
// stages: milliseconds spent in each parse stage, for the import timings report.

import { blobSource } from '../utils/fmSave/container.js'
import { exportSave } from '../utils/fmSave/exportSave.js'

/** Times consecutive named stages: each lasts until the next different stage starts. */
function stageTimer() {
  const stages = {}
  let current
  let startedAt = 0
  const close = (now) => {
    if (current) stages[current] = (stages[current] ?? 0) + (now - startedAt)
  }
  return {
    stages,
    enter(stage) {
      // 'done' only reports the decoded count: decoding ends when the next stage starts.
      if (stage === current || stage === 'done') return
      const now = performance.now()
      close(now)
      current = stage
      startedAt = now
    },
    finish() {
      close(performance.now())
      current = undefined
    },
  }
}

// maxCareerHistoryUpload in src/api/career_history.go.
const MAX_CAREER_BYTES = 48 * 2 ** 20

const gzip = (text) =>
  new Response(new Blob([text]).stream().pipeThrough(new CompressionStream('gzip'))).blob()

self.onmessage = async ({ data }) => {
  const timer = stageTimer()
  try {
    const { csv, careerJson, careerJsonWithoutStats, summary } = await exportSave(
      blobSource(data.file),
      (progress) => {
        timer.enter(progress.stage)
        self.postMessage({ type: 'progress', ...progress })
      },
      { onSquad: (squad) => self.postMessage({ type: 'squad', ...squad }) }
    )
    // A whole-database export (~25 MB) exceeds the default upload limit; gzip brings it
    // to roughly a third, and /api/upload inflates `.csv.gz` uploads.
    timer.enter('gzip')
    const gzipped = await gzip(csv)
    // Career history (~85 MB of JSON on a long save, 30-40 MB gzipped) goes up in its own request afterwards.
    let career
    if (careerJson) {
      timer.enter('careerGzip')
      career = await gzip(careerJson)
      if (career.size > MAX_CAREER_BYTES) {
        career = await gzip(careerJsonWithoutStats())
        summary.warnings.push('career history is too large to keep detailed stats of past seasons')
      }
    }
    timer.finish()
    self.postMessage({ type: 'done', csv: gzipped, career, summary, stages: timer.stages })
  } catch (error) {
    timer.finish()
    self.postMessage({
      type: 'error',
      message: error?.message ?? String(error),
      kind: error?.kind,
      stages: timer.stages,
    })
  }
}
