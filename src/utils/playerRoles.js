// Roles are named "position - name - duty", for example "DM - Anchor - Defend". FM27 roles have
// no duty: a player has one role with the ball and one without it, and the phase takes the duty's
// place, for example "DM - Half Back - In Possession".

const IN_POSSESSION = 'In Possession'

export function parseRole(roleName) {
  const [position = '', name = position, duty = ''] = (roleName || '').split(' - ')
  return { position, name, duty }
}

/**
 * A role's name for lists of roles that count: "DC - Centre-Back - In Possession" is shown as
 * "DC - Centre-Back", because those lists hold no roles without the ball.
 */
export const roleLabel = (roleName) => (roleName || '').replace(` - ${IN_POSSESSION}`, '')

const bestFirst = (roles) =>
  Array.isArray(roles) ? [...roles].sort((a, b) => b.score - a.score) : []

/** The roles of a player as `{ roleName, score }`, best first. FM27: those with the ball. */
export const rolesOf = (player) => bestFirst(player?.roleSpecificOveralls)

/**
 * The FM27 roles of a player without the ball, best first. They count towards neither the overall
 * rating nor the best role. Only a player's details and squads have them, not the player list.
 */
export const outOfPossessionRolesOf = (player) => bestFirst(player?.outOfPossessionRoles)

/** Whether the player is rated on FM27 roles. */
export const hasPhaseRoles = (player) =>
  parseRole(player?.roleSpecificOveralls?.[0]?.roleName).duty === IN_POSSESSION

/** How well a player fits a role, with or without the ball, or null when they do not play there. */
export const roleScore = (player, roleName) => {
  const isRole = (role) => role.roleName === roleName
  const found =
    player?.roleSpecificOveralls?.find?.(isRole) ?? player?.outOfPossessionRoles?.find?.(isRole)
  return found?.score ?? null
}
