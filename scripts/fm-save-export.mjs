#!/usr/bin/env node
// Decode an FM27 .fm save without a browser: the same parser and CSV export the Save Import
// page runs in its worker (src/utils/fmSave/exportSave.js), for agents, scripts and the CLI.
//
//   node scripts/fm-save-export.mjs <save.fm> [--out <dir>] [--overwrite]
//   npm run export:save -- <save.fm> --out <dir>
//
// Writes <dir>/players.csv.gz (the FM-style CSV /api/upload and `fmdash datasets import`
// read) and <dir>/save-context.json (the Save context to pass as --save-context), then prints
// the import summary as JSON on stdout. Progress goes to stderr. The save is only read.
//
// It also writes <dir>/league-tables.json, the active leagues' tables, when the save has any.
//
//   fmdash datasets import <dir>/players.csv.gz --save-context <dir>/save-context.json
//   fmdash datasets upload <dir>/players.csv.gz --save-context <dir>/save-context.json

import { closeSync, existsSync, fstatSync, mkdirSync, openSync, readSync, rmSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { gzipSync } from 'node:zlib'
import { exportPlayers } from '../src/utils/fmSave/exportSave.js'
import { saveContextFromSummary } from '../src/utils/fmSave/saveContext.js'

const USAGE = 'usage: node scripts/fm-save-export.mjs <save.fm> [--out <dir>] [--overwrite]'

function parseArgs(argv) {
  const args = { save: undefined, out: '.', overwrite: false }
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i]
    if (arg === '--out') args.out = argv[++i]
    else if (arg === '--overwrite') args.overwrite = true
    else if (arg === '--help' || arg === '-h') args.help = true
    else if (!arg.startsWith('--') && args.save === undefined) args.save = arg
    else throw new Error(`unexpected argument ${arg}`)
  }
  if (!args.help && (!args.save || !args.out)) throw new Error('a save path is required')
  return args
}

/** A container source (see src/utils/fmSave/container.js) reading the file in place. */
function fileSource(fd) {
  return {
    size: fstatSync(fd).size,
    read: async (offset, length) => {
      const buffer = new Uint8Array(length)
      let done = 0
      while (done < length) {
        const n = readSync(fd, buffer, done, length - done, offset + done)
        if (n === 0) break
        done += n
      }
      return done === length ? buffer : buffer.subarray(0, done)
    },
  }
}

async function main() {
  let args
  try {
    args = parseArgs(process.argv.slice(2))
  } catch (error) {
    console.error(`${error.message}\n${USAGE}`)
    return 2
  }
  if (args.help) {
    console.log(USAGE)
    return 0
  }
  const outDir = resolve(args.out)
  const csvPath = join(outDir, 'players.csv.gz')
  const contextPath = join(outDir, 'save-context.json')
  const tablesPath = join(outDir, 'league-tables.json')
  for (const path of [csvPath, contextPath, tablesPath]) {
    if (existsSync(path) && !args.overwrite) {
      console.error(`${path} exists; pass --overwrite to replace it`)
      return 6
    }
  }

  let fd
  try {
    fd = openSync(args.save, 'r')
  } catch (error) {
    console.error(`cannot open ${args.save}: ${error.message}`)
    return 3
  }
  let result
  let lastStage
  try {
    // Not exportSave: the careers aren't written here, and building them runs a large save out
    // of Node's default heap.
    result = await exportPlayers(fileSource(fd), ({ stage, current, total }) => {
      if (stage !== lastStage) console.error(`[fm-save-export] ${stage}`)
      else if (total) console.error(`[fm-save-export] ${stage} ${current}/${total}`)
      lastStage = stage
    })
  } catch (error) {
    console.error(`cannot decode ${args.save}: ${error.message}`)
    return error?.kind === 'unsupported' ? 3 : 1
  } finally {
    closeSync(fd)
  }

  mkdirSync(outDir, { recursive: true })
  writeFileSync(csvPath, gzipSync(Buffer.from(result.csv)))
  const context = saveContextFromSummary(result.summary)
  writeFileSync(contextPath, `${JSON.stringify(context, null, 2)}\n`)
  if (result.leagueTables) writeFileSync(tablesPath, `${JSON.stringify(result.leagueTables)}\n`)
  else rmSync(tablesPath, { force: true }) // of the save that --overwrite replaces
  const leagueTables = result.leagueTables ? tablesPath : undefined
  // The careers weren't read, so their counts would say 0 whatever the save holds.
  const { withCareer: _careers, withProgress: _progress, ...summary } = result.summary
  console.log(JSON.stringify({ csv: csvPath, saveContext: contextPath, leagueTables, summary }, null, 2))
  return 0
}

process.exitCode = await main()
