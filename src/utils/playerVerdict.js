import { contractMonths, plural, surnameOf, uidOf, valueText, wageText } from './playerFacts'
import { parseRole, roleScore } from './playerRoles'

const CONTRACT_NOTICE_MONTHS = 12
const RIVAL_CONTRACT_NOTICE_MONTHS = 6

function ordinal(n) {
  const suffix = n % 100 > 10 && n % 100 < 14 ? 'th' : { 1: 'st', 2: 'nd', 3: 'rd' }[n % 10]
  return `${n}${suffix || 'th'}`
}
const rankText = (rank, noun) => (rank === 1 ? noun : `${ordinal(rank)}-${noun}`)
const endsText = (months) => (months === 0 ? 'within a month' : `in ${plural(months, 'month')}`)

/**
 * What a player is, or would be, in the user's squad for a role.
 * @param {Object} player
 * @param {string} roleName
 * @param {Object[]} squad The players of the managed club
 * @param {string} currency
 * @returns {{ headline: string, detail: string }}
 */
export function getVerdict(player, roleName, squad, currency) {
  const role = parseRole(roleName).name
  const score = roleScore(player, roleName)
  const isOwn = squad.some((other) => uidOf(other) === uidOf(player))
  const rivals = squad
    .filter((other) => uidOf(other) !== uidOf(player) && roleScore(other, roleName) !== null)
    .sort((a, b) => roleScore(b, roleName) - roleScore(a, roleName))
  const [top] = rivals
  const lead = top ? score - roleScore(top, roleName) : 0
  const topText = top && `${top.name} (${roleScore(top, roleName)})`

  let headline
  if (!top) headline = isOwn ? `Your only ${role}` : `You have nobody who plays ${role}`
  else {
    const rank = 1 + rivals.filter((other) => roleScore(other, roleName) > score).length
    const standing = `your ${rankText(rank, `best ${role}`)}`
    if (lead === 0)
      headline = `${isOwn ? 'Level' : 'Would be level'} with ${topText} as ${standing}`
    else {
      headline = `${isOwn ? 'Your' : 'Would be your'} ${standing.slice(5)}, `
      headline += lead > 0 ? `${lead} better than ${topText}` : `behind ${topText}`
    }
  }

  const detail = []
  const value = valueText(player, currency)
  if (!isOwn && value !== '–') detail.push(`Valued at ${value}`)
  if (player.wageAmount > 0) {
    const higher = squad.filter(
      (other) => uidOf(other) !== uidOf(player) && other.wageAmount > player.wageAmount
    ).length
    const rank = `your ${rankText(higher + 1, 'highest wage')}`
    detail.push(`${wageText(player, currency)} a week ${isOwn ? 'is' : 'would be'} ${rank}`)
  }
  const months = contractMonths(player)
  if (months !== null && months <= CONTRACT_NOTICE_MONTHS)
    detail.push(`Contract ends ${endsText(months)}`)
  if (top && !isOwn) {
    const years = Number(player.age) - Number(top.age)
    if (years)
      detail.push(
        `${plural(Math.abs(years), 'year')} ${years > 0 ? 'older' : 'younger'} than ${surnameOf(top)}`
      )
    const topMonths = contractMonths(top)
    if (topMonths !== null && topMonths <= RIVAL_CONTRACT_NOTICE_MONTHS)
      detail.push(`${surnameOf(top)}'s own contract ends ${endsText(topMonths)}`)
  }
  return { headline: `${headline}.`, detail: detail.map((text) => `${text}.`).join(' ') }
}
