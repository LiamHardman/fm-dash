// The career-history upload: every player's seasons (careerHistory.js), keyed by the CSV's
// UID column, with club names resolved and stored once. /api/career-history ingests it
// (src/api/career_history.go, which checks the same version and fields). The monthly attributes
// of the managed club's players (attributeHistory.js) go along as `progress`, and the rest of each
// season's statistics as `stats`: a player's seasons with appearances, in their order, each as the
// values of `stats.fields` (careerHistory.js packStats), in base64.

import { HISTORY_ATTRIBUTE_KEYS } from './attributeHistory.js'
import { unpackSeasons } from './careerHistory.js'
import { clubDisplayName } from './clubs.js'
import { DETAIL_STATS } from './seasonStats.js'

// Version 1 had friendlies and internationals in the club seasons, and no stats.
export const CAREER_EXPORT_VERSION = 2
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
 * @param {string} [gameDate] the save's ISO date, which dates the monthly attributes
 * @param {{ teamOnly?: boolean }} [options] teamOnly: leave out all but the managed club's
 *   players, and mark the document so, for other players not to seem to have no career
 * @returns {{ json: string, jsonWithoutStats: () => string, players: number, seasons: number, progress: number } | undefined}
 *   undefined when no player has a career or monthly attributes
 */
export function careerHistoryJson(players, clubs, gameDate, { teamOnly = false } = {}) {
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
  const statEntries = []
  let seasonCount = 0
  for (const player of players) {
    if (teamOnly && !player.managed) continue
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
    const key = JSON.stringify(String(player.uniqueId))
    entries.push(`${key}:${JSON.stringify(seasons)}`)
    if (player.careerStats?.length) statEntries.push(`${key}:"${base64(player.careerStats)}"`)
  }
  const progress = progressOf(players, gameDate)
  if (entries.length === 0 && !progress) return undefined
  const head =
    `{"version":${CAREER_EXPORT_VERSION},${teamOnly ? '"scope":"team",' : ''}"fields":${JSON.stringify(CAREER_EXPORT_FIELDS)},` +
    `"clubs":${JSON.stringify(names)},` +
    (progress ? `"progress":${JSON.stringify(progress)},` : '')
  const stats = `"stats":{"fields":${JSON.stringify(DETAIL_STATS)},"players":{${statEntries.join(',')}}},`
  const tail = `"players":{${entries.join(',')}}}`
  return {
    json: head + stats + tail,
    jsonWithoutStats: () => head + tail,
    players: entries.length,
    seasons: seasonCount,
    progress: progress ? Object.keys(progress.players).length : 0,
  }
}

// A career's stats are a few kilobytes at most, well under the limit on arguments.
const base64 = (bytes) => btoa(String.fromCharCode(...bytes))

/**
 * The monthly attributes: `players` maps a UID to snapshots, oldest first, each in the order of
 * `attributes`. `end` is the month (YYYY-MM) of everyone's newest snapshot.
 */
function progressOf(players, gameDate) {
  if (!gameDate) return undefined
  const entries = players
    .filter((player) => player.attributeHistory && player.uniqueId !== undefined && player.name)
    .map((player) => [player.uniqueId, player.attributeHistory])
  if (entries.length === 0) return undefined
  return {
    attributes: HISTORY_ATTRIBUTE_KEYS,
    end: gameDate.slice(0, 7),
    players: Object.fromEntries(entries),
  }
}
