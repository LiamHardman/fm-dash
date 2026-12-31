// The whole save -> CSV pipeline the import worker runs, kept free of worker and DOM APIs
// so the manual real-save test exercises exactly what the browser does.

import { careerHistoryJson } from './careerExport.js'
import { attachCareerHistory } from './careerHistory.js'
import { playersToCsv } from './exportCsv.js'
import { leaguesByReputation } from './leagues.js'
import { leagueTablesDocument } from './leagueTables.js'
import { resolveManagedClub } from './managedClub.js'
import { parseSave } from './parse.js'

/**
 * Parse a save and build its FM-style CSV text plus the import summary. No column needs the
 * careers, which take as long again to read, so they are left to readCareers.
 * @param {{size:number, read(offset:number, length:number):Promise<Uint8Array>}} source
 * @param {(progress: {stage: string, current?: number, total?: number}) => void} [onProgress]
 * @param {{onSquad?: (squad: {csv: string, rows: number, managedClub?: object,
 *   saveName?: string, gameDate?: string}) => void, topPercent?: number}} [options]
 *   onSquad gets the managed club's own CSV (no season stats) before the rest is decoded.
 *   It is not called when the save's managed club can't be resolved.
 *   topPercent leaves out all but the best players and the managed club's (parseGameDb).
 */
export async function exportPlayers(source, onProgress = () => {}, { onSquad, topPercent } = {}) {
  const sendSquad = (squad, clubs, metadata) => {
    const managedClub = resolveManagedClub(metadata.managedClubUniqueId, clubs, squad)
    if (!managedClub) return
    const { csv, rows } = playersToCsv(squad)
    if (rows === 0) return
    onSquad({
      csv,
      rows,
      managedClub,
      saveName: metadata.saveName,
      build: metadata.build,
      gameDate: metadata.gameDate,
    })
  }
  const parsed = await parseSave(source, onProgress, {
    onSquad: onSquad && sendSquad,
    topPercent,
  })
  onProgress({ stage: 'exporting' })
  const { csv, rows, skipped } = playersToCsv(parsed.players)
  const players = parsed.players
  const count = (predicate) => players.filter(predicate).length
  const managedClub = resolveManagedClub(parsed.metadata.managedClubUniqueId, parsed.clubs, players)

  /**
   * The career history, which uploads after the CSV (saveImportStore.js).
   * @param {{teamOnly?: boolean}} [options] only the managed club's players
   * @returns {Promise<{career: ReturnType<typeof careerHistoryJson>, warnings: string[]}>}
   *   career is undefined when the save has none
   */
  const readCareers = async ({ teamOnly = false } = {}) => {
    onProgress({ stage: 'career' })
    const warnings = []
    const report = await attachCareerHistory(parsed.save, players, warnings, onProgress, {
      teamOnly,
    })
    Object.assign(parsed.report, report)
    onProgress({ stage: 'exporting' })
    const career = careerHistoryJson(players, parsed.clubs, parsed.metadata.gameDate, { teamOnly })
    return { career, warnings }
  }

  return {
    csv,
    parsed,
    leagueTables: leagueTablesDocument(parsed.leagueTables),
    hasTeam: players.some((player) => player.managed),
    readCareers,
    summary: {
      saveName: parsed.metadata.saveName,
      build: parsed.metadata.build,
      gameDate: parsed.metadata.gameDate,
      players: rows,
      skipped,
      keptGender: parsed.report.keptGender,
      excludedByGender: parsed.report.excludedByGender,
      topPercent: parsed.report.topPercent,
      playersInSave: parsed.report.playersInSave,
      withClub: count((p) => p.clubName && p.name),
      withDivision: count((p) => p.leagueName && p.name),
      withWage: count((p) => p.wage !== undefined && p.name),
      withValue: count((p) => p.transferValue !== undefined && p.name),
      withStats: count((p) => p.seasonStats && p.name),
      withCareer: 0,
      withProgress: 0,
      elapsedMs: parsed.report.elapsedMs,
      warnings: parsed.report.warnings,
      leagues: leaguesByReputation(
        players.filter((player) => player.name),
        parsed.clubs
      ),
      ...(managedClub ? { managedClub } : {}),
    },
  }
}

/** The whole export at once, careers included, for scripts and tests. Options as exportPlayers. */
export async function exportSave(source, onProgress, { careerTeamOnly = false, ...options } = {}) {
  const { readCareers, summary, csv, parsed, leagueTables } = await exportPlayers(
    source,
    onProgress,
    options
  )
  const { career, warnings } = await readCareers({ teamOnly: careerTeamOnly })
  summary.withCareer = career?.players ?? 0
  summary.withProgress = career?.progress ?? 0
  summary.warnings.push(...warnings)
  return {
    csv,
    leagueTables,
    careerJson: career?.json,
    careerJsonWithoutStats: career?.jsonWithoutStats,
    parsed,
    summary,
  }
}
