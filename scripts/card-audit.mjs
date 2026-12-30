#!/usr/bin/env node
// Find the players whose Overall doesn't fit their card stats or Current Ability, in FM27 saves:
//
//   node scripts/card-audit.mjs <save.fm>... [--out card-audit] [--limit 100]
//   python3 -m http.server 8089 --bind 0.0.0.0 --directory card-audit
//
// Decodes each save, rates it with the app's own Go code (`fmdash cards audit`) and writes a
// website (scripts/card-audit/) with their cards and FM attributes. The saves are
// only read.

import { execFile } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs, promisify } from 'node:util'

const scripts = dirname(fileURLToPath(import.meta.url))
const USAGE = 'usage: node scripts/card-audit.mjs <save.fm>... [--out card-audit] [--limit 100]'

const run = async (command, args, cwd) =>
  (await promisify(execFile)(command, args, { cwd, maxBuffer: 1 << 30 })).stdout

/** Audit one save. */
async function audit(save, dir, cli, limit) {
  await run(process.execPath, [join(scripts, 'fm-save-export.mjs'), save, '--out', dir])
  const context = join(dir, 'save-context.json')
  const csv = join(dir, 'players.csv.gz')
  // A workspace of its own, so that a changed configuration can't affect the ratings.
  const workspace = join(dir, 'workspace')
  const args = ['--save-context', context, '--limit', limit, '--workspace', workspace, '--quiet']
  const report = JSON.parse(await run(cli, ['cards', 'audit', csv, ...args])).data
  console.error(`${save}: ${report.players} players`)
  return report
}

async function main() {
  let values, positionals
  try {
    ;({ values, positionals } = parseArgs({
      allowPositionals: true,
      options: {
        out: { type: 'string', default: 'card-audit' },
        limit: { type: 'string', default: '100' },
      },
    }))
    if (!positionals.length) throw new Error('a save path is required')
  } catch (error) {
    console.error(`${error.message}\n${USAGE}`)
    return 2
  }
  const work = mkdtempSync(join(tmpdir(), 'card-audit-'))
  try {
    const cli = join(work, process.platform === 'win32' ? 'fmdash.exe' : 'fmdash')
    await run('go', ['build', '-o', cli, '.'], join(scripts, '../src/api'))
    const reports = []
    // Two at a time: a large save takes a few GB of memory while it is decoded.
    for (let i = 0; i < positionals.length; i += 2) {
      const pair = positionals.slice(i, i + 2)
      const pending = pair.map((save, j) => audit(save, join(work, String(i + j)), cli, values.limit))
      reports.push(...(await Promise.all(pending)))
    }
    const out = resolve(values.out)
    const config = join(scripts, 'card-audit/vite.config.js')
    await run(process.execPath, [join(scripts, '../node_modules/vite/bin/vite.js'), 'build', '--config', config, '--outDir', out])
    writeFileSync(join(out, 'reports.json'), JSON.stringify(reports))
    console.log(out)
    return 0
  } catch (error) {
    console.error(error.message)
    return 1
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}

process.exitCode = await main()
