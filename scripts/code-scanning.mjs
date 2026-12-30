#!/usr/bin/env node
// Code scanning alerts for the /dependabot skill, which may not call the GitHub API directly.
//
//   node scripts/code-scanning.mjs list                      open alerts on main
//   node scripts/code-scanning.mjs count                     how many there are
//   node scripts/code-scanning.mjs flow <number>             where the data comes from and goes
//   node scripts/code-scanning.mjs dismiss <number> <why>    dismiss as a false positive
//
// It can only dismiss as "false positive", with a reason, and never a critical alert.
import { execFileSync } from 'node:child_process'

const MAIN = 'refs/heads/main'
const api = (path, ...args) =>
  JSON.parse(
    execFileSync('gh', ['api', `repos/{owner}/{repo}/code-scanning/${path}`, ...args], {
      encoding: 'utf8',
      maxBuffer: 1 << 30,
      stdio: ['ignore', 'pipe', 'inherit'],
    })
  )
const fail = (message) => {
  console.error(message)
  process.exit(1)
}
const severity = (alert) => alert.rule.security_severity_level ?? alert.rule.severity
const openAlerts = () =>
  api(`alerts?state=open&ref=${MAIN}&per_page=100`, '--paginate', '--slurp').flat()
const place = ({ physicalLocation: p }) => `${p.artifactLocation.uri}:${p.region?.startLine ?? '?'}`

const [command, id, ...words] = process.argv.slice(2)
if (id !== undefined && !/^\d+$/.test(id)) fail('The alert number must be a number.')

if (command === 'list') {
  for (const alert of openAlerts()) {
    const { location, message } = alert.most_recent_instance
    console.log(`#${alert.number} [${severity(alert)}] ${alert.rule.id} ${location.path}:${location.start_line}`)
    console.log(`    ${message.text.replaceAll('\n', ' ')}`)
  }
} else if (command === 'count') {
  console.log(openAlerts().length)
} else if (command === 'flow' && id) {
  const alert = api(`alerts/${id}`)
  console.log(`#${id} ${alert.rule.id} [${severity(alert)}] ${alert.state}\n${alert.rule.full_description}\n`)
  const { category } = alert.most_recent_instance
  const analysis = api(`analyses?ref=${MAIN}&per_page=100`).find((a) => a.category === category)
  if (!analysis) fail(`No analysis of main in category ${category}.`)
  const sarif = api(`analyses/${analysis.id}`, '-H', 'Accept: application/sarif+json')
  const result = sarif.runs
    .flatMap((run) => run.results ?? [])
    .find((r) => r.properties?.['github/alertNumber'] === Number(id))
  if (!result) fail('The latest analysis of main does not have this alert.')
  console.log(`Reported at ${result.locations.map(place).join(', ')}`)
  const flows = (result.codeFlows ?? []).flatMap((flow) => flow.threadFlows)
  if (!flows.length) console.log('This rule reports no data flow.')
  const shown = flows.slice(0, 20)
  shown.forEach((flow, i) => {
    console.log(`\nPath ${i + 1} of ${flows.length}`)
    for (const { location } of flow.locations) console.log(`  ${place(location)}  ${location.message?.text ?? ''}`)
  })
  if (flows.length > shown.length) console.log(`\n${flows.length - shown.length} more paths not shown.`)
} else if (command === 'dismiss' && id) {
  const why = words.join(' ').trim()
  if (why.length < 40 || why.length > 280) fail(`Give the reason in 40 to 280 characters (it has ${why.length}).`)
  const alert = api(`alerts/${id}`)
  if (alert.state !== 'open') fail(`Alert ${id} is ${alert.state}, not open.`)
  if (severity(alert) === 'critical') fail('Critical alerts are for the owner to decide.')
  const done = api(
    `alerts/${id}`, '-X', 'PATCH', '-f', 'state=dismissed',
    '-f', 'dismissed_reason=false positive', '-f', `dismissed_comment=${why}`
  )
  console.log(`#${id} ${done.state}: ${done.dismissed_comment}`)
} else {
  fail('Usage: code-scanning.mjs list | count | flow <number> | dismiss <number> <why>')
}
