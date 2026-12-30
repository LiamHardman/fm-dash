// The team of the season of a division: the best rated regular player for each slot of a 3-3-4-1.
// The World XI's Team of the Year cards are raised the same way.

import { boostPlayer, clampNumber, getOverallValue } from './cardBoost'

const MIN_APPEARANCES = 5

const totsShape = [
  {
    group: 'ATT',
    slots: [
      {
        key: 'att-left',
        displayPreference: ['LW', 'LM', 'ST', 'RW', 'RM'],
        eligible: ['LW', 'AML', 'LM', 'ML', 'ST', 'STC', 'CF', 'RW', 'AMR', 'RM', 'MR'],
      },
      {
        key: 'att-centre',
        displayPreference: ['ST', 'LW', 'RW', 'LM', 'RM'],
        eligible: ['ST', 'STC', 'CF', 'LW', 'AML', 'LM', 'ML', 'RW', 'AMR', 'RM', 'MR'],
      },
      {
        key: 'att-right',
        displayPreference: ['RW', 'RM', 'ST', 'LW', 'LM'],
        eligible: ['RW', 'AMR', 'RM', 'MR', 'ST', 'STC', 'CF', 'LW', 'AML', 'LM', 'ML'],
      },
    ],
  },
  {
    group: 'MID',
    slots: Array.from({ length: 3 }, (_, index) => ({
      key: `mid-${index}`,
      displayPreference: ['CM', 'CDM', 'CAM'],
      eligible: ['CM', 'MC', 'CDM', 'DM', 'CAM', 'AMC'],
    })),
  },
  {
    group: 'DEF',
    slots: [
      {
        key: 'def-lb',
        displayPosition: 'LB',
        displayPreference: ['LB'],
        eligible: ['LB', 'DL', 'LWB', 'WBL'],
      },
      {
        key: 'def-lcb',
        displayPosition: 'CB',
        displayPreference: ['CB'],
        eligible: ['CB', 'DC', 'D', 'SW'],
      },
      {
        key: 'def-rcb',
        displayPosition: 'CB',
        displayPreference: ['CB'],
        eligible: ['CB', 'DC', 'D', 'SW'],
      },
      {
        key: 'def-rb',
        displayPosition: 'RB',
        displayPreference: ['RB'],
        eligible: ['RB', 'DR', 'RWB', 'WBR'],
      },
    ],
  },
  {
    group: 'GK',
    slots: [
      {
        key: 'gk',
        displayPosition: 'GK',
        displayPreference: ['GK'],
        eligible: ['GK', 'Goalkeeper'],
      },
    ],
  },
]

const displayPositionAliases = {
  GK: ['GK', 'Goalkeeper'],
  LB: ['LB', 'DL', 'LWB', 'WBL'],
  CB: ['CB', 'DC', 'D', 'SW'],
  RB: ['RB', 'DR', 'RWB', 'WBR'],
  CM: ['CM', 'MC', 'M'],
  CDM: ['CDM', 'DM'],
  CAM: ['CAM', 'AMC', 'AM'],
  LW: ['LW', 'AML'],
  LM: ['LM', 'ML'],
  ST: ['ST', 'STC', 'CF'],
  RW: ['RW', 'AMR'],
  RM: ['RM', 'MR'],
}

const knownPositionCodes = [
  ...new Set([
    ...Object.values(displayPositionAliases).flat(),
    ...['RWB', 'LWB', 'IF', 'TQ', 'F9', 'D', 'M', 'AM'],
  ]),
]
  .map((position) => position.toUpperCase())
  .sort((a, b) => b.length - a.length)

const getPerformanceStat = (player, keys) => {
  const stats = player?.performanceStatsNumeric || player?.PerformanceStatsNumeric || {}
  const attrs = player?.attributes || {}

  for (const key of keys) {
    const raw = stats[key] ?? attrs[key]
    if (raw === null || raw === undefined || raw === '' || raw === '-') continue
    const value = Number(String(raw).replaceAll('%', '').replaceAll(',', '').trim())
    if (!Number.isNaN(value)) return value
  }

  return null
}

const getPlayerPositionCodes = (player) => {
  const codes = new Set()

  for (const pos of player?.shortPositions || player?.short_positions || []) {
    if (pos) codes.add(String(pos).toUpperCase())
  }

  const rawPosition = String(player?.position || '').toUpperCase()
  for (const code of knownPositionCodes) {
    const pattern = new RegExp(`(^|[^A-Z])${code}([^A-Z]|$)`)
    if (pattern.test(rawPosition)) codes.add(code)
  }

  const sideGroups = rawPosition.matchAll(/\b(D|WB|M|AM)\s*\(([^)]+)\)/g)
  for (const match of sideGroups) {
    const family = match[1]
    const sides = match[2]

    if (family === 'D') {
      codes.add('D')
      if (sides.includes('C')) codes.add('DC')
      if (sides.includes('R')) codes.add('DR')
      if (sides.includes('L')) codes.add('DL')
    }
    if (family === 'WB') {
      if (sides.includes('R')) codes.add('WBR')
      if (sides.includes('L')) codes.add('WBL')
    }
    if (family === 'M') {
      codes.add('M')
      if (sides.includes('C')) codes.add('MC')
      if (sides.includes('R')) codes.add('MR')
      if (sides.includes('L')) codes.add('ML')
    }
    if (family === 'AM') {
      codes.add('AM')
      if (sides.includes('C')) codes.add('AMC')
      if (sides.includes('R')) codes.add('AMR')
      if (sides.includes('L')) codes.add('AML')
    }
  }

  for (const parsedPosition of player?.parsedPositions || []) {
    const normalized = String(parsedPosition).toLowerCase()
    if (normalized.includes('goalkeeper')) codes.add('GK')
    if (
      normalized.includes('back') ||
      normalized.includes('defender') ||
      normalized.includes('sweeper')
    ) {
      codes.add('D')
    }
    if (normalized.includes('midfielder')) codes.add('M')
    if (normalized.includes('striker') || normalized.includes('winger')) codes.add('ST')
  }

  return codes
}

const canPlayAny = (codes, positions) => {
  return positions.some((position) => codes.has(String(position).toUpperCase()))
}

const canPlayDisplayPosition = (codes, position) => {
  return canPlayAny(codes, displayPositionAliases[position] || [position])
}

const getSlotDisplayPosition = (player, slot) => {
  if (slot.displayPosition) return slot.displayPosition
  const codes = getPlayerPositionCodes(player)

  for (const displayPosition of slot.displayPreference || []) {
    if (canPlayDisplayPosition(codes, displayPosition)) return displayPosition
  }

  return slot.displayPreference?.[0] || ''
}

const getSlotFitScore = (player, slot) => {
  const codes = getPlayerPositionCodes(player)
  const index = (slot.displayPreference || []).findIndex((displayPosition) =>
    canPlayDisplayPosition(codes, displayPosition)
  )

  return index === -1 ? 99 : index
}

const getPlayerSelectionKey = (player) => player?.uid || player?.UID || player?.id || player?.name

const getPositionBonus = (displayPosition) => {
  if (displayPosition === 'GK') return 0
  if (['LW', 'LM', 'RW', 'RM'].includes(displayPosition)) return 3
  return displayPosition === 'ST' ? 2 : 1
}

/** The player raised for a special card, judged against the averages of their division. */
const upgradePlayer = (player, displayPosition, rating, averages, cap) => {
  const baseOverall = getOverallValue(player)
  const leagueOverall = averages.overall || baseOverall || 65
  const ratingBonus = rating ? clampNumber((rating - averages.rating) * 1.3, -1.5, 2.5) : 0
  const belowLeagueBoost = Math.max(0, leagueOverall - baseOverall) * 0.68
  const aboveLeagueDiscount = Math.max(0, baseOverall - leagueOverall) * 0.08
  const boost = 8 + belowLeagueBoost - aboveLeagueDiscount + ratingBonus
  // Never below what the player already has.
  const highest = Math.max(baseOverall, cap)
  const targetOverall = Math.round(clampNumber(baseOverall + boost, baseOverall + 4, highest))
  return boostPlayer(player, {
    displayPosition,
    targetOverall,
    positionBonus: getPositionBonus(displayPosition),
    defaultRelevance: 0.25,
  })
}

const createTotsPlayer = (player, displayPosition, averages) => ({
  ...upgradePlayer(
    player,
    displayPosition,
    player.totsRating,
    averages,
    displayPosition === 'GK' ? 94 : 96
  ),
  totsBaseOverall: getOverallValue(player),
  cardEdition: 'tots',
  totsDisplayPosition: displayPosition,
})

const average = (values, fallback) =>
  values.length ? values.reduce((a, b) => a + b, 0) / values.length : fallback

const getAverageRating = (player) =>
  getPerformanceStat(player, ['Av Rat', 'Rating', 'Average Rating'])

/**
 * A stat of the player's first-team matches. Only who also played for reserve or youth teams has it
 * apart ("-" for none); for others it is the season's (src/api/first_team.go).
 */
const getFirstTeamStat = (player, key, getSeasonStat) =>
  player.attributes?.[key] ? getPerformanceStat(player, [key]) : getSeasonStat(player)
const getFirstTeamRating = (player) =>
  getFirstTeamStat(player, 'First Team Rating', getAverageRating)
const getFirstTeamAppearances = (player) =>
  getFirstTeamStat(player, 'First Team Apps', (p) =>
    getPerformanceStat(p, ['Apps', 'Appearances', 'Aps'])
  )

const averagesOf = (players) => ({
  overall: average(
    players.map(getOverallValue).filter((overall) => overall > 0),
    65
  ),
  rating: average(
    players.map(({ totsRating }) => totsRating).filter((rating) => rating !== null),
    6.8
  ),
})

/**
 * Team of the Year cards for a lineup, with the upgrade a Team of the Season card gets but up to 99.
 * @param {{player: Object, displayPosition: string}[]} lineup Position as on a card, such as "CB"
 * @param {Object} leagueAverages { overall, rating } of each player's league, by
 *   "division|country", as leagues of different countries can share a name
 * @returns {Array} The upgraded players, in the same order
 */
export function createTeamOfTheYear(lineup, leagueAverages) {
  return lineup.map(({ player, displayPosition }) => ({
    ...upgradePlayer(
      player,
      displayPosition,
      getFirstTeamRating(player),
      leagueAverages[`${player.division}|${player.basedIn ?? ''}`] ?? averagesOf([]),
      99
    ),
    cardEdition: 'toty',
  }))
}

/**
 * The best eleven of a division by average rating in first-team matches. A save puts a club's
 * reserve and youth players in its division too: they don't count.
 * @param {Array} teams Teams with their `players`, and the `firstTeamStats` by uid of those who also
 *   played for its other teams
 * @param {string} division Only first-team players of this division count
 * @returns {{rows: Array, totalPlayers: number, playersWithRating: number,
 *   playersWithFiveApps: number, hasPlayers: boolean}}
 */
export function buildTeamOfTheSeason(teams, division) {
  const players = teams.flatMap((team) =>
    (team.players || [])
      .filter((player) => player?.division === division && !(player.teamSlot > 1))
      .map((player) => {
        const stats = team.firstTeamStats?.[player.uid]
        // Not kept on the player: with attributes they would pass for fully loaded.
        const season = stats ? { ...player, attributes: stats } : player
        return {
          ...player,
          totsRating: getFirstTeamRating(season),
          totsAppearances: getFirstTeamAppearances(season),
        }
      })
  )
  const rated = players.filter((player) => player.totsRating !== null)
  const isRegular = (player) =>
    player.totsAppearances !== null && player.totsAppearances >= MIN_APPEARANCES
  const eligible = rated.filter(isRegular)
  const averages = averagesOf(players)

  const selected = new Set()
  const pickPlayer = (slot) => {
    const [best] = eligible
      .filter((player) => !selected.has(getPlayerSelectionKey(player)))
      .filter((player) => canPlayAny(getPlayerPositionCodes(player), slot.eligible))
      .sort(
        (a, b) =>
          getSlotFitScore(a, slot) - getSlotFitScore(b, slot) ||
          b.totsRating - a.totsRating ||
          b.totsAppearances - a.totsAppearances ||
          getOverallValue(b) - getOverallValue(a)
      )
    if (!best) return null
    selected.add(getPlayerSelectionKey(best))
    return createTotsPlayer(best, getSlotDisplayPosition(best, slot), averages)
  }
  const rows = totsShape.map((row) => ({
    group: row.group,
    slots: row.slots.map((slot, index) => ({ index, player: pickPlayer(slot) })),
  }))

  return {
    rows,
    totalPlayers: players.length,
    playersWithRating: rated.length,
    playersWithFiveApps: players.filter(isRegular).length,
    hasPlayers: rows.some((row) => row.slots.some((slot) => slot.player)),
  }
}
