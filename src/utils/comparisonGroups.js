import { parseRole, rolesOf } from './playerRoles'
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

/** The positions a player can play: those listed, and those of their roles. */
export function getPlayablePositions(player) {
  return [
    ...new Set([
      ...deriveShortPositionsFromPositionString(player?.position),
      ...rolesOf(player).map(({ roleName }) => parseRole(roleName).position),
    ]),
  ].filter(Boolean)
}

/** The position of the player's best role, or else the first they can play. */
export function getMainPosition(player) {
  const [best] = rolesOf(player)
  return parseRole(best?.roleName).position || getPlayablePositions(player)[0] || null
}

const groupsOf = (groups, positions) =>
  Object.keys(groups).filter((group) =>
    groups[group].some((position) => positions.includes(position))
  )

const EVERYONE = 'Global'

/** The name of a group in a sentence, such as "strikers". */
export const groupText = (group) =>
  group === EVERYONE ? 'all players' : group.replace(' (Central)', '').toLowerCase()

const groupLabel = (group) => {
  if (group === EVERYONE) return 'Everyone'
  const text = groupText(group)
  return text[0].toUpperCase() + text.slice(1)
}

/** The groups that a player can be compared with, as options for a select. */
export function getComparisonOptions(player) {
  const positions = getPlayablePositions(player)
  const detailed = groupsOf(DETAILED_GROUPS, positions)
  // Goalkeepers and sweepers have no narrower group.
  const broad = groupsOf(BROAD_GROUPS, positions).filter(
    (group) => detailed.length === 0 || group === 'Goalkeepers'
  )
  return [...broad, ...detailed, EVERYONE].map((value) => ({ label: groupLabel(value), value }))
}

/** The most telling group for a position: the narrowest one. */
export const getComparisonGroup = (position) =>
  groupsOf(DETAILED_GROUPS, [position])[0] || groupsOf(BROAD_GROUPS, [position])[0] || EVERYONE
