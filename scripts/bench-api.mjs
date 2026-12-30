#!/usr/bin/env node
// Times the API requests behind each page, on a real save's exported players.csv.gz.
//
//   node scripts/bench-api.mjs <server-binary> <players.csv.gz> [--runs 7] [--out result.json]
//
// Starts the server on its own port with an empty temporary DATASETS_DIR, uploads the table,
// waits for percentiles, then times each request with the derived cache cleared before every
// run (cold) and once more straight after (warm). Bodies are hashed, order-independently for
// lists whose ties the API does not order, so two builds can be compared for equal output.
import { spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { Agent, request } from 'node:http'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { performance } from 'node:perf_hooks'
import { gunzipSync, zstdDecompressSync } from 'node:zlib'

const [binary, csv, ...rest] = process.argv.slice(2)
const option = (name, fallback) => (rest.includes(name) ? rest[rest.indexOf(name) + 1] : fallback)
const runs = Number(option('--runs', 7))
const out = option('--out')
const port = Number(option('--port', 18391))
const base = `http://127.0.0.1:${port}`
const dir = mkdtempSync(join(tmpdir(), 'fmdash-bench-'))
const agent = new Agent({ keepAlive: true })
const median = (xs) => xs.toSorted((a, b) => a - b)[xs.length >> 1]
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

const server = spawn(resolve(binary), ['serve'], {
  cwd: resolve(import.meta.dirname, '../src/api'), // JSON weights are read from ./public
  env: {
    PATH: process.env.PATH, HOME: dir, PORT: String(port), DATASETS_DIR: dir,
    LOG_LEVEL: 'ERROR', MAX_UPLOAD_SIZE: '100', GOMEMLIMIT: '2500MiB',
    DATASET_CACHE_MAX_BYTES: String(1536 << 20),
  },
  stdio: ['ignore', 'ignore', 'inherit'],
})
const cleanUp = () => {
  server.kill()
  rmSync(dir, { recursive: true, force: true })
}
process.on('exit', cleanUp)

// The order of equal-rated teams is not defined by the API.
const canonical = (text) => {
  const value = JSON.parse(text)
  return Array.isArray(value) ? value.map((v) => JSON.stringify(v)).sort().join('\n') : text
}
const get = async (path) => {
  // As a browser asks; the body is decoded outside the timing.
  const started = performance.now()
  const response = await new Promise((ok, fail) => {
    const headers = { Accept: 'application/json', 'Accept-Encoding': 'gzip, deflate, br, zstd' }
    request(base + path, { headers, agent }, ok).on('error', fail).end()
  })
  const first = performance.now() - started
  const chunks = []
  for await (const chunk of response) chunks.push(chunk)
  const total = performance.now() - started
  const wire = Buffer.concat(chunks)
  const decode = { zstd: zstdDecompressSync, gzip: gunzipSync }[response.headers['content-encoding']]
  const decoded = () => (decode ? decode(wire) : wire)
  if (response.statusCode !== 200) throw new Error(`${path}: ${response.statusCode} ${decoded()}`)
  return { first, total, wireBytes: wire.length, get body() { return decoded() } }
}

for (let i = 0; ; i++) {
  try { await get('/api/health'); break } catch (e) { if (i > 100) throw e; await sleep(100) }
}
const form = new FormData()
form.append('echo', 'none')
form.append('playerFile', new File([readFileSync(csv)], 'players.csv.gz', { type: 'application/gzip' }))
let started = performance.now()
const uploaded = await fetch(`${base}/api/upload`, { method: 'POST', body: form })
const upload = await uploaded.json()
if (!uploaded.ok) throw new Error(JSON.stringify(upload))
const uploadMs = performance.now() - started
const id = upload.datasetId
for (;;) {
  const status = await (await fetch(`${base}/api/percentiles-status/${id}`)).json()
  if (status.ready) break
  if (performance.now() - started > 90_000) { console.error('percentiles never ready', status); break }
  await sleep(100)
}
const publishedMs = performance.now() - started
await sleep(4000) // let the background save finish

const leagues = JSON.parse((await get(`/api/leagues/${id}`)).body)
const division = encodeURIComponent('Bulgarian First League')
const requests = {
  'players (scripts and exports)': `/api/players/${id}`,
  'summary (every page)': `/api/dataset-summary/${id}`,
  'performance players (Performance)': `/api/performance-players/${id}?position=ST`,
  'save analysis (charts)': `/api/save-analysis/${id}?part=charts`,
  'world xi (Dashboard)': `/api/world-xi/${id}?by=performance`,
  'top teams (Teams page)': `/api/top-teams/${id}?limit=100`,
  'team data (Team view)': `/api/team-data/${id}/team/PFK%20Montana`,
  'nations summary (Nations page)': `/api/nations-summary/${id}`,
  'nation players (Nations page)': `/api/nation-top-players/${id}/Bulgaria?limit=35`,
  'performance (API only)': `/api/performance/${id}?`,
  'leagues (Leagues page)': `/api/leagues/${id}`,
  'league teams (Leagues page)': `/api/teams/${id}/${division}`,
  'divisions (filters)': `/api/divisions/${id}`,
}
const clear = () => get(`/api/players/${id}?clear_cache=true&minAge=99`)
const results = { players: upload.playerCount, leagues: leagues.length, uploadMs, publishedMs, runs, requests: {} }
for (const [name, path] of Object.entries(requests)) {
  const cold = []
  const first = []
  const warm = []
  let hash
  let bytes
  let wireBytes
  // The whole-database lists take seconds each and are not cached server-side: fewer runs.
  const large = /^\/api\/(players|performance)\//.test(path)
  const n = large ? Math.min(runs, 3) : runs
  for (let i = 0; i < n + 1; i++) {
    await clear()
    const a = await get(path)
    if (i === 0) {
      const { body } = a
      bytes = body.length
      wireBytes = a.wireBytes
      const normal = body.length < 50e6 ? canonical(body.toString()) : body
      hash = createHash('sha256').update(normal).digest('hex').slice(0, 16)
      continue // warm-up
    }
    cold.push(a.total)
    first.push(a.first)
    if (!large) warm.push((await get(path)).total)
  }
  results.requests[name] = {
    coldMs: median(cold), minMs: Math.min(...cold), maxMs: Math.max(...cold),
    firstByteMs: median(first), warmMs: large ? null : median(warm), bytes, wireBytes, hash,
  }
}
const row = (cells) => console.log(cells.map((c, i) => (i ? String(c).padStart(11) : String(c).padEnd(33))).join(''))
console.log(`upload ${uploadMs.toFixed(0)} ms, published ${publishedMs.toFixed(0)} ms, ${results.players} players`)
row(['request', 'cold ms', 'min', 'max', 'warm ms', 'MB', 'wire MB', 'hash'])
for (const [name, r] of Object.entries(results.requests))
  row([name, r.coldMs.toFixed(1), r.minMs.toFixed(1), r.maxMs.toFixed(1), r.warmMs?.toFixed(1) ?? '-', (r.bytes / 1e6).toFixed(2), (r.wireBytes / 1e6).toFixed(2), r.hash.slice(0, 8)])
if (out) writeFileSync(out, JSON.stringify(results, null, 2))
process.exit(0)
