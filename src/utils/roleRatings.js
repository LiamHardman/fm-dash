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
  // The Scouting page rates thousands of players at once, so this builds nothing per player.
  const ratings = player?.roleSpecificOveralls
  const prefix = `${position} - `
  let best = 0
  if (Array.isArray(ratings)) {
    for (const { roleName, score } of ratings) {
      if (roleName === role && score) return score
      if (score > best && roleName.startsWith(prefix)) best = score
    }
  } else if (ratings) {
    if (ratings[role]) return ratings[role]
    for (const roleName in ratings) {
      if (ratings[roleName] > best && roleName.startsWith(prefix)) best = ratings[roleName]
    }
  }
  return best || player?.Overall || player?.overall || 0
}
