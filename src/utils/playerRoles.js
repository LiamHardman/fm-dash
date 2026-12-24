// Roles are named "position - name - duty", for example "DM - Anchor - Defend".

export function parseRole(roleName) {
  const [position = '', name = position, duty = ''] = (roleName || '').split(' - ')
  return { position, name, duty }
}

/** The roles of a player as `{ roleName, score }`, best first. */
export function rolesOf(player) {
  const roles = player?.roleSpecificOveralls
  return Array.isArray(roles) ? [...roles].sort((a, b) => b.score - a.score) : []
}

/** How well a player fits a role, or null when they do not play there. */
export const roleScore = (player, roleName) =>
  player?.roleSpecificOveralls?.find?.((role) => role.roleName === roleName)?.score ?? null
