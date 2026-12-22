// A player's ratings per role ("ST - Poacher"), which arrive as a list or as an object.
const roleEntries = (player) => {
  const ratings = player?.roleSpecificOveralls
  if (!ratings) return []
  return Array.isArray(ratings)
    ? ratings.map(({ roleName, score }) => [roleName, score])
    : Object.entries(ratings)
}

/** The name of the player's best role in a position such as "ST", or null. */
export function getBestRole(player, position) {
  let best = [null, 0]
  for (const entry of roleEntries(player)) {
    if (entry[0].startsWith(`${position} - `) && entry[1] > best[1]) best = entry
  }
  return best[0]
}

/**
 * The player's rating in a role, or else their best one in the position, or else overall. The
 * upgrade finder on the server compares players by the same rule (upgradeRating).
 */
export function getRoleRating(player, role, position) {
  const ratings = new Map(roleEntries(player))
  return (
    ratings.get(role) ||
    ratings.get(getBestRole(player, position)) ||
    player?.Overall ||
    player?.overall ||
    0
  )
}
