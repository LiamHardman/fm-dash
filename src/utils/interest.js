// How likely a player is to join the managed club: the server's guess from the reputation and ability
// of both, the player's own club and nation and time without a club (docs/TRANSFER_INTEREST.md).
// Lists have it as player.interest, for save imports only.

/** Best first, by the server's names. */
export const INTEREST_LEVELS = [
  { value: 'likely', label: 'Likely' },
  { value: 'possible', label: 'Possible' },
  { value: 'doubtful', label: 'Doubtful' },
  { value: 'unlikely', label: 'Unlikely' },
]

export const INTEREST_HINT =
  "A guess from the player's club, reputation, ability and nation, not the game's own answer"

/** The choices of a filter: the lowest interest to show. The last level would leave out nobody. */
export const INTEREST_CHOICES = INTEREST_LEVELS.slice(0, -1).map(({ value, label }, index) => ({
  value,
  label: index === 0 ? label : `${label} or better`,
}))

/** "Likely", or an empty text when it isn't known. */
export const interestText = (level) =>
  INTEREST_LEVELS.find(({ value }) => value === level)?.label ?? ''

/** 4 for the best level down to 1, or null. */
export const interestRank = (level) => {
  const index = INTEREST_LEVELS.findIndex(({ value }) => value === level)
  return index < 0 ? null : INTEREST_LEVELS.length - index
}
