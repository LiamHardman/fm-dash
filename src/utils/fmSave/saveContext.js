// The Save context a save import sends with its upload (the saveContext form field, kept by
// src/api/save_context.go): the save's name, build and in-game date, how many players have
// each optional column, and the leagues of highest reputation. The browser import and
// scripts/fm-save-export.mjs both build it here.

const COVERAGE_KEYS = ['players', 'withClub', 'withDivision', 'withWage', 'withValue', 'withStats']
// The server picks the top five of these.
const MAX_LEAGUES = 20

/** The Save context of a whole-save export, from exportSave's summary. */
export function saveContextFromSummary(summary) {
  const context = {}
  for (const key of ['saveName', 'build', 'gameDate']) {
    if (summary?.[key]) context[key] = summary[key]
  }
  for (const key of COVERAGE_KEYS) {
    if (Number.isInteger(summary?.[key]) && summary[key] >= 0) context[key] = summary[key]
  }
  if (summary?.topPercent < 100) {
    context.topPercent = summary.topPercent
    context.playersInSave = summary.playersInSave
  }
  if (summary?.warnings?.length) context.warnings = summary.warnings.map(String)
  if (summary?.leagues?.length) context.leagues = summary.leagues.slice(0, MAX_LEAGUES)
  return context
}

/**
 * The Save context of the squad sent ahead (the worker's 'squad' message): name, build and
 * date only. The build decides which game's roles the squad is rated on. It carries no coverage counts, which would describe the squad rather than the save.
 */
export function squadSaveContext(squad) {
  const context = {}
  if (squad?.saveName) context.saveName = squad.saveName
  if (squad?.build) context.build = squad.build
  if (squad?.gameDate) context.gameDate = squad.gameDate
  return context
}
