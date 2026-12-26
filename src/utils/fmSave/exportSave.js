// The whole save -> CSV pipeline the import worker runs, kept free of worker and DOM APIs
// so the manual real-save test exercises exactly what the browser does.

import { careerHistoryJson } from './careerExport.js'
import { playersToCsv } from './exportCsv.js'
import { leaguesByReputation } from './leagues.js'
import { resolveManagedClub } from './managedClub.js'
import { parseSave } from './parse.js'

/**
 * Parse a save and build its FM-style CSV text plus the import summary.
 * @param {{size:number, read(offset:number, length:number):Promise<Uint8Array>}} source
 * @param {(progress: {stage: string, current?: number, total?: number}) => void} [onProgress]
 * @param {{onSquad?: (squad: {csv: string, rows: number, managedClub?: object,
 *   saveName?: string, gameDate?: string}) => void}} [options]
 *   onSquad gets the managed club's own CSV (no season stats) before the rest is decoded.
 *   It is not called when the save's managed club can't be resolved.
 */
export async function exportSave(source, onProgress = () => {}, { onSquad } = {}) {
  const parsed = await parseSave(
    source,
    onProgress,
    onSquad && {
      onSquad: (squad, clubs, metadata) => {
        const managedClub = resolveManagedClub(metadata.managedClubUid, clubs, squad)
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
      },
    }
  )
  onProgress({ stage: 'exporting' })
  const { csv, rows, skipped } = playersToCsv(parsed.players)
  const players = parsed.players
  const count = (predicate) => players.filter(predicate).length
  const managedClub = resolveManagedClub(parsed.metadata.managedClubUid, parsed.clubs, players)
  // Career history uploads beside the CSV (saveImportStore.js); undefined when the save had none.
  const career = careerHistoryJson(players, parsed.clubs, parsed.metadata.gameDate)
  return {
    csv,
    careerJson: career?.json,
    careerJsonWithoutStats: career?.jsonWithoutStats,
    parsed,
    summary: {
      saveName: parsed.metadata.saveName,
      build: parsed.metadata.build,
      gameDate: parsed.metadata.gameDate,
      players: rows,
      skipped,
      keptGender: parsed.report.keptGender,
      excludedByGender: parsed.report.excludedByGender,
      withClub: count((p) => p.clubName && p.name),
      withDivision: count((p) => p.leagueName && p.name),
      withWage: count((p) => p.wage !== undefined && p.name),
      withValue: count((p) => p.transferValue !== undefined && p.name),
      withStats: count((p) => p.seasonStats && p.name),
      withCareer: career?.players ?? 0,
      withProgress: career?.progress ?? 0,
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
