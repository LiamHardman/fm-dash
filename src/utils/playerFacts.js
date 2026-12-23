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

export const plural = (count, noun) => `${count} ${noun}${count === 1 ? '' : 's'}`
