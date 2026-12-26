// Where a Dataset's Current Ability comes from. Save imports carry the game's true CA
// (`saveCa`, which the backend copies into `ca`); CSV and HTML imports only have the
// fm21-cas estimate. Derived, never stored: any player with saveCa > 0 makes it 'save'.

/** @returns {'save' | 'estimated'} */
export function caSourceOf(players) {
  return Array.isArray(players) && players.some((player) => player?.saveCa > 0)
    ? 'save'
    : 'estimated'
}

/** Whether any player carries a true PA, which only save imports have. */
export const paAvailableIn = (players) =>
  Array.isArray(players) && players.some((player) => player?.pa > 0)

/** The label for CA columns, axes and filters: "CA" for true CA, "Est. CA" otherwise. */
export function caLabel(source) {
  return source === 'save' ? 'CA' : 'Est. CA'
}

/**
 * The detail view's badge of true ability from the save, holding whichever of CA and PA
 * the Settings toggles show; undefined for a player not from a save, or with both off.
 * The CA of an earlier year is an estimate (see playerInYear), marked with "~".
 * A save PA below 0 is an unresolved range and is decoded as absent: shown as "–".
 */
export function saveAbilityBadgeFor(player, { showCA, showPA }) {
  if (!(player?.saveCa > 0)) return undefined
  const parts = []
  const names = []
  if (showCA) {
    parts.push(`CA ${abilityText(player)}`)
    names.push('Current')
  }
  if (showPA) {
    parts.push(`PA ${player.pa > 0 ? player.pa : '–'}`)
    names.push('Potential')
  }
  if (parts.length === 0) return undefined
  const tooltip =
    showCA && player.caIsEstimate
      ? `Current Ability estimated from the attributes of then${showPA ? '. Potential Ability from the save' : ''}`
      : `True ${names.join(' / ')} Ability from the save`
  return { label: parts.join(' / '), tooltip }
}

/** The save's CA, or "~152" for the estimate of an earlier year. */
export const abilityText = ({ saveCa, caIsEstimate }) => `${caIsEstimate ? '~' : ''}${saveCa}`
