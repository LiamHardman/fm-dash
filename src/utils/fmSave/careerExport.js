// The career-history upload: every player's seasons (careerHistory.js), keyed by the CSV's
// UID column, with club names resolved and stored once. /api/career-history ingests it
// (src/api/career_history.go, which checks the same version and fields).

import { unpackSeasons } from './careerHistory.js'
import { clubDisplayName } from './clubs.js'

export const CAREER_EXPORT_VERSION = 1
// One array per season, in this order. club indexes `clubs` (-1: no club). teamSlot is the
// team's place in its club's list, 1 = first team (0 when unknown). year 0 = current season.
export const CAREER_EXPORT_FIELDS = [
  'year',
  'kind',
  'club',
  'teamSlot',
  'starts',
  'subs',
  'goals',
  'assists',
  'minutes',
  'ratingSum',
  'rated',
]

/**
 * @param {object[]} players parsed players with `career` (packed) and `uniqueId`
 * @param {import('./clubs.js').ClubIndex|undefined} clubs
 * @returns {{ json: string, players: number, seasons: number } | undefined} undefined when no
 *   player has a career
 */
export function careerHistoryJson(players, clubs) {
  const names = []
  const nameIndex = new Map()
  const indexOf = (name) => {
    if (!name) return -1
    let index = nameIndex.get(name)
    if (index === undefined) {
      index = names.length
      names.push(name)
      nameIndex.set(name, index)
    }
    return index
  }
  const teamCache = new Map()
  const team = (teamId) => {
    let hit = teamCache.get(teamId)
    if (!hit) {
      const club = teamId >= 0 ? clubs?.teamFields(teamId) : undefined
      hit = club ? [indexOf(clubDisplayName(club)), club.slot + 1] : [-1, 0]
      teamCache.set(teamId, hit)
    }
    return hit
  }

  const entries = []
  let seasonCount = 0
  for (const player of players) {
    if (!player.career || player.uniqueId === undefined || !player.name) continue
    const seasons = unpackSeasons(player.career).map((season) => {
      const [club, teamSlot] = team(season.team)
      return [
        season.year,
        season.kind,
        club,
        teamSlot,
        season.starts,
        season.subs,
        season.goals,
        season.assists,
        season.minutes,
        season.ratingSum,
        season.rated,
      ]
    })
    seasonCount += seasons.length
    entries.push(`${JSON.stringify(String(player.uniqueId))}:${JSON.stringify(seasons)}`)
  }
  if (entries.length === 0) return undefined
  const json =
    `{"version":${CAREER_EXPORT_VERSION},"fields":${JSON.stringify(CAREER_EXPORT_FIELDS)},` +
    `"clubs":${JSON.stringify(names)},"players":{${entries.join(',')}}}`
  return { json, players: entries.length, seasons: seasonCount }
}
