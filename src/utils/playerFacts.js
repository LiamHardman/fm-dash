import { formatCurrency } from './currencyUtils'

export const uidOf = (player) => player?.uid ?? player?.UID

/** "Jun 2058" for "2058-06-30", or an empty text without a date. */
export function monthText(date) {
  const parsed = new Date(`${date}T00:00:00Z`)
  return date && !Number.isNaN(parsed.getTime())
    ? parsed.toLocaleDateString('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' })
    : ''
}

// An amount with the text that the import had for it, which may be a range or "Not for Sale".
function moneyText(amount, currency, text = '') {
  const known = text.trim() !== '' && text.trim() !== '-'
  if (!(amount > 0) && (!known || /^\D?0(\s*p\/w)?$/i.test(text.trim()))) return '–'
  return formatCurrency(amount, currency, text).replace(/\s*p\/w$/i, '')
}

export const valueText = (player, currency) =>
  moneyText(player.transferValueAmount, currency, player.transfer_value)

/** The weekly wage, without saying that it is weekly. */
export const wageText = (player, currency) => moneyText(player.wageAmount, currency, player.wage)

export const surnameOf = ({ name = '' }) => name.trim().split(/\s+/).at(-1)

/** Months until the contract ends, or null when that is not known. Under a month is 0. */
export function contractMonths({ contractEnd, contractDays }) {
  return contractEnd && contractDays >= 0 ? Math.floor(contractDays / 30.4) : null
}

/** Days left on the contract. The server leaves out a zero. */
export const contractDaysOf = (player) => player.contractDays ?? (player.contractEnd ? 0 : null)

/** Contracts with fewer days left than this are worth a warning. */
export const EXPIRING_DAYS = 92

/** The time left on a contract: "24 days", "12 mo" or "2.7 yr". */
export function contractText(days) {
  if (days === null) return '–'
  if (days < EXPIRING_DAYS) return `${days} ${days === 1 ? 'day' : 'days'}`
  if (days < 700) return `${Math.round(days / 30.4)} mo`
  return `${Number((days / 365).toFixed(1))} yr`
}

const monthsText = (months) => (months % 12 ? `${months} mo` : `${months / 12} yr`)

/** The limits of the contract filter: "up to 6 mo", "1 yr–2 yr" or "over 4 yr". 0 is no limit. */
export function contractRangeText({ min = 0, max = 0 } = {}) {
  if (min > 0 && max > 0) return `${monthsText(min)}–${monthsText(max)}`
  if (min > 0) return `over ${monthsText(min)}`
  return max > 0 ? `up to ${monthsText(max)}` : ''
}

export const plural = (count, noun) => `${count} ${noun}${count === 1 ? '' : 's'}`
