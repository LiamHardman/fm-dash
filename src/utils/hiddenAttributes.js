// Hidden and personality attributes carried by FM27 save imports (player.hiddenAttributes,
// keyed by FM's names). Display and filtering only: no rating, Overall, MBR or CA path
// reads them.

export const HIDDEN_ATTRIBUTE_GROUPS = [
  {
    name: 'Hidden',
    attributes: [
      'Consistency',
      'Important Matches',
      'Versatility',
      'Injury Proneness',
      'Dirtiness',
    ],
  },
  {
    name: 'Personality',
    attributes: [
      'Adaptability',
      'Ambition',
      'Controversy',
      'Loyalty',
      'Pressure',
      'Professionalism',
      'Sportsmanship',
      'Temperament',
    ],
  },
]
export const HIDDEN_ATTRIBUTES = HIDDEN_ATTRIBUTE_GROUPS.flatMap((group) => group.attributes)

// Lower is better for these: their colour scale is inverted and their filter is a maximum.
export const LOWER_IS_BETTER = new Set(['Injury Proneness', 'Dirtiness', 'Controversy'])

/** Some player in the Dataset carries hidden attributes (only save imports do). */
export function hasHiddenAttributes(players) {
  return (
    Array.isArray(players) &&
    players.some(
      (player) => player?.hiddenAttributes && Object.keys(player.hiddenAttributes).length > 0
    )
  )
}

export function hiddenAttributeValue(player, name) {
  return player?.hiddenAttributes?.[name]
}

/** The 1-20 value to feed the shared attribute colour scale (inverted where lower is better). */
export function hiddenAttributeColorValue(name, value) {
  if (value === undefined || value === null) return value
  return LOWER_IS_BETTER.has(name) ? 21 - value : value
}

const keyOf = (name) => name.replace(/\s+/g, '')

/** The currentFilters key for an attribute: minHidden<Key>, or maxHidden<Key> when lower is better. */
export function hiddenFilterKey(name) {
  return `${LOWER_IS_BETTER.has(name) ? 'max' : 'min'}Hidden${keyOf(name)}`
}
