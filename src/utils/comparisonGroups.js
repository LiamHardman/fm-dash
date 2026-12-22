import { deriveShortPositionsFromPositionString } from './playerUtils'

// The groups of players that the server calculates percentiles for, and their positions.
const BROAD_GROUPS = {
  Goalkeepers: ['GK'],
  Defenders: ['SW', 'DR', 'DL', 'DC', 'WBR', 'WBL'],
  Midfielders: ['DM', 'MC', 'MR', 'ML', 'AMC', 'AMR', 'AML'],
  Attackers: ['ST'],
}
const DETAILED_GROUPS = {
  'Full-backs': ['DR', 'DL'],
  'Centre-backs': ['DC'],
  'Wing-backs': ['WBR', 'WBL'],
  'Defensive Midfielders': ['DM'],
  'Central Midfielders': ['MC'],
  'Wide Midfielders': ['MR', 'ML'],
  'Attacking Midfielders (Central)': ['AMC'],
  Wingers: ['AMR', 'AML'],
  Strikers: ['ST'],
}

const roleEntries = (player) =>
  Array.isArray(player?.roleSpecificOveralls) ? player.roleSpecificOveralls : []

const positionOfRole = (role) => role?.roleName.split(' - ')[0]

/** The positions a player can play: those listed, and those of their roles. */
export function getPlayablePositions(player) {
  return [
    ...new Set([
      ...deriveShortPositionsFromPositionString(player?.position),
      ...roleEntries(player).map(positionOfRole),
    ]),
  ].filter(Boolean)
}

/** The position of the player's best role, or else the first they can play. */
export function getMainPosition(player) {
  const best = roleEntries(player).reduce(
    (top, role) => (role.score > (top?.score ?? 0) ? role : top),
    null
  )
  return positionOfRole(best) || getPlayablePositions(player)[0] || null
}

const groupsOf = (groups, positions) =>
  Object.keys(groups).filter((group) =>
    groups[group].some((position) => positions.includes(position))
  )

/** The groups that a player can be compared with, as options for a select. */
export function getComparisonOptions(player) {
  const positions = getPlayablePositions(player)
  return [
    { label: 'Overall Dataset', value: 'Global' },
    ...[...groupsOf(BROAD_GROUPS, positions), ...groupsOf(DETAILED_GROUPS, positions)].map(
      (group) => ({ label: `vs. ${group}`, value: group })
    ),
  ]
}

/** The most telling group to compare a player with: that of their best role. */
export function getDefaultComparisonGroup(player) {
  const position = [getMainPosition(player)]
  return groupsOf(DETAILED_GROUPS, position)[0] || groupsOf(BROAD_GROUPS, position)[0] || 'Global'
}

const TOP_DIVISIONS = {
  England: ['Premier League'],
  Spain: ['La Liga', 'Primera División', 'Primera Division'],
  Germany: ['Bundesliga', '1. Bundesliga'],
  France: ['Ligue 1'],
  Italy: ['Serie A'],
}

/** Which divisions to compare a player with at first: a top player with the top five. */
export function getDefaultDivisionFilter({ division, basedIn } = {}) {
  // Other countries have a Premier League too, so the country decides when it is known.
  const names = TOP_DIVISIONS[basedIn] || Object.values(TOP_DIVISIONS).flat()
  const isTop =
    names.includes(division) || (names.includes('Ligue 1') && division?.startsWith('Ligue 1'))
  return isTop ? 'top5' : 'all'
}
