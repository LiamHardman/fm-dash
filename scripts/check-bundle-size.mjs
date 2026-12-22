// Fails when the scripts or styles that dist/index.html loads on every page outgrow their budget.
// Run after `npm run build`. Raise a budget only for code that every page really needs; load
// anything else on demand (src/utils/lazyDialog.js, defineAsyncComponent, import()).
import { readFileSync, statSync } from 'node:fs'
import path from 'node:path'

const BUDGETS_KB = { js: 580, css: 270 }

const dist = path.resolve(import.meta.dirname, '../dist')
const html = readFileSync(path.join(dist, 'index.html'), 'utf8')
const urls = [...html.matchAll(/<(?:script|link)\b[^>]*?(?:src|href)="(\/[^"]+\.(?:js|css))"/g)].map(
  (match) => match[1]
)

let failed = false
for (const [type, budget] of Object.entries(BUDGETS_KB)) {
  const files = urls
    .filter((url) => url.endsWith(`.${type}`))
    .map((url) => ({ url, kb: statSync(path.join(dist, url)).size / 1000 }))
  if (!files.length) throw new Error(`dist/index.html loads no ${type} file: has its format changed?`)
  const total = files.reduce((sum, file) => sum + file.kb, 0)
  for (const { url, kb } of files) console.log(`${kb.toFixed(1).padStart(8)} kB  ${url}`)
  console.log(`${total.toFixed(1).padStart(8)} kB  initial ${type}, budget ${budget} kB\n`)
  if (total > budget) {
    console.error(`The initial ${type} is over its budget by ${(total - budget).toFixed(1)} kB.`)
    failed = true
  }
}
process.exit(failed ? 1 : 0)
