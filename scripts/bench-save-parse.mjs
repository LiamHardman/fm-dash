#!/usr/bin/env node
// Times the save import a browser runs (src/utils/fmSave/exportSave.js) on a real save.
//
//   node scripts/bench-save-parse.mjs <save.fm> [--runs 3] [--src <repo>/src] [--csv out.csv]
//        [--top 10] [--career team]
//
// --src points at another checkout's src directory, to compare two versions of the parser. Prints
// the median milliseconds of each stage and a hash of the CSV, career and summary, which must not
// change when only the speed does. Each run is a fresh process, as each import is a fresh worker.
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { closeSync, fstatSync, openSync, readSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const [save, ...rest] = process.argv.slice(2)
const option = (name, fallback) => (rest.includes(name) ? rest[rest.indexOf(name) + 1] : fallback)
const src = resolve(option('--src', join(import.meta.dirname, '../src')))

if (rest.includes('--child')) {
  const { exportSave } = await import(pathToFileURL(join(src, 'utils/fmSave/exportSave.js')).href)
  const fd = openSync(save, 'r')
  const source = {
    size: fstatSync(fd).size,
    read: async (offset, length) => {
      const buffer = new Uint8Array(length)
      return buffer.subarray(0, readSync(fd, buffer, 0, length, offset))
    },
  }
  const stages = {}
  let current = 'opening'
  let at = performance.now()
  const started = at
  const enter = (stage) => {
    if (stage === current || stage === 'done') return
    const now = performance.now()
    stages[current] = (stages[current] ?? 0) + now - at
    current = stage
    at = now
  }
  let squadMs
  const result = await exportSave(source, (p) => enter(p.stage), {
    topPercent: Number(option('--top', 100)),
    careerTeamOnly: option('--career') === 'team',
    onSquad: () => {
      squadMs = performance.now() - started
    },
  })
  enter('end')
  const { elapsedMs: _, ...summary } = result.summary
  const hash = createHash('sha256')
    .update(result.csv)
    .update(result.careerJson ?? '')
    .update(JSON.stringify(summary))
    .digest('hex')
  closeSync(fd)
  if (option('--csv')) writeFileSync(option('--csv'), result.csv)
  const { maxRSS } = process.resourceUsage()
  stages.squadReady = squadMs
  stages.total = performance.now() - started
  console.log(JSON.stringify({ stages, hash: hash.slice(0, 16), rows: summary.players, maxRSS }))
} else {
  const runs = Array.from({ length: Number(option('--runs', 3)) }, () => {
    const child = spawnSync(process.execPath, [...process.argv.slice(1), '--child'], {
      encoding: 'utf8',
      maxBuffer: 1e8,
    })
    if (child.status !== 0) throw new Error(child.stderr)
    return JSON.parse(child.stdout.trim().split('\n').at(-1))
  })
  const median = (xs) => xs.toSorted((a, b) => a - b)[xs.length >> 1]
  for (const stage of Object.keys(runs[0].stages))
    console.log(stage.padEnd(16), median(runs.map((r) => r.stages[stage])).toFixed(0).padStart(7), 'ms')
  console.log('peak memory'.padEnd(16), (median(runs.map((r) => r.maxRSS)) / 1024).toFixed(0).padStart(7), 'MB')
  console.log(`rows ${runs[0].rows}, output hash ${[...new Set(runs.map((r) => r.hash))].join(' / ')}`)
}
