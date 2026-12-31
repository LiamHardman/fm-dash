// The Managed club detected from a save: the club's unique id in save_game_summary, resolved
// through the save's club index to the names the export prints.

import { clubByUniqueId, clubDisplayName } from './clubs.js'

/**
 * `{club, division, transferBudget?, spareWages?}` for the import summary, or undefined unless the id resolves to a
 * club that at least one exported (named) player plays for and that has a derived Division.
 * @param {number|undefined} uniqueId metadata.managedClubUniqueId
 * @param {import('./clubs.js').ClubIndex|undefined} clubs
 * @param {Array<{name?: string, clubName?: string}>} players
 */
export function resolveManagedClub(uniqueId, clubs, players) {
  if (!uniqueId || !clubs) return undefined
  const record = clubByUniqueId(clubs, uniqueId)
  const club = clubDisplayName(record)
  const division = record?.leagueName
  if (!club || !division) return undefined
  if (!players.some((player) => player.name && player.clubName === club)) return undefined
  const { budgets } = record
  return {
    club,
    division,
    ...(budgets && { transferBudget: budgets.transfer, spareWages: budgets.wage }),
  }
}
