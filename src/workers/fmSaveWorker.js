// Parses an FM27 .fm save off the main thread and turns it into an FM-style CSV that
// /api/upload ingests. The save itself never leaves the browser.
//
// in:  { file: File, topPercent?: number, careerScope?: 'all' | 'team' }
// out: { type: 'progress', stage, current?, total? }
//      { type: 'squad', csv: string, rows, managedClub, saveName?, build, gameDate? }
//        the managed club's players (no season stats), before the rest is decoded; not sent
//        when the save's managed club can't be resolved
//      { type: 'players', csv: Blob (gzipped CSV), leagueTables?, summary, stages }
//        every player that was asked for. The import is usable from here on
//      { type: 'career', teamOnly, career: Blob (gzipped career-history JSON) }
//        the managed club's careers, then a second one with everyone's if careerScope is 'all'
//      { type: 'end', warnings }  the careers are all sent
//      { type: 'error', message, kind?, stages }  after 'players', only careers are lost
// stages: milliseconds spent in each parse stage, for the import timings report.

import { blobSource } from '../utils/fmSave/container.js'
import { exportPlayers } from '../utils/fmSave/exportSave.js'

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

// ~85 MB of JSON on a long save, 30-40 MB gzipped.
async function gzipCareer({ json, jsonWithoutStats }, warnings) {
  const career = await gzip(json)
  if (career.size <= MAX_CAREER_BYTES) return career
  warnings.push('career history is too large to keep detailed stats of past seasons')
  return gzip(jsonWithoutStats())
}

self.onmessage = async ({ data }) => {
  const timer = stageTimer()
  try {
    let { csv, leagueTables, summary, hasTeam, readCareers } = await exportPlayers(
      blobSource(data.file),
      (progress) => {
        timer.enter(progress.stage)
        self.postMessage({ type: 'progress', ...progress })
      },
      {
        onSquad: (squad) => self.postMessage({ type: 'squad', ...squad }),
        topPercent: data.topPercent,
      }
    )
    // A whole-database export (~25 MB) exceeds the default upload limit; gzip brings it
    // to roughly a third, and /api/upload inflates `.csv.gz` uploads.
    timer.enter('gzip')
    const gzipped = await gzip(csv)
    csv = undefined // ~100 MB that the careers can use
    timer.finish()
    self.postMessage({ type: 'players', csv: gzipped, leagueTables, summary, stages: timer.stages })

    // Careers take as long again, and no other page waits for them. The managed club's come
    // first: the user looks at those players first, and there are few enough to be quick.
    const teamOnly = data.careerScope === 'team'
    let passes = [true, false]
    if (teamOnly) passes = [true]
    else if (!hasTeam) passes = [false]
    let warnings = []
    for (const team of passes) {
      const read = await readCareers({ teamOnly: team })
      warnings = read.warnings // the last pass covers the others
      if (!read.career) continue
      const career = await gzipCareer(read.career, warnings)
      self.postMessage({ type: 'career', teamOnly: team, career })
    }
    if (teamOnly && !hasTeam) {
      warnings.push('your club was not found in this save, so no career history was imported')
    }
    self.postMessage({ type: 'end', warnings })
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
