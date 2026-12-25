// What a shortlisted player would cost now, in the currency and wage period that a list plans in.
// Datasets have a currency symbol, and lists a currency code.

const CURRENCIES = {
  $: 'USD',
  '£': 'GBP',
  '€': 'EUR',
  A$: 'AUD',
  CA$: 'CAD',
  '¥': 'JPY',
  R$: 'BRL',
  CHF: 'CHF',
}
// Saves have weekly wages.
const WEEKS = { week: 1, month: 52 / 12, year: 52 }
const DEFAULT_CURRENCY = 'USD'

const hasAmounts = ({ items = [], scenarios = [] }) =>
  items.some((item) => item.targetFee || item.targetWage) ||
  scenarios.some(
    (scenario) =>
      scenario.feeBudget ||
      scenario.wageBudget ||
      (scenario.sales || []).some((sale) => sale.fee || sale.wage)
  )

/**
 * Has a list plan in the currency of a dataset, while it is still on the default currency and no
 * amount depends on that.
 */
export function adoptCurrency(list, currencySymbol) {
  const currency = CURRENCIES[currencySymbol]
  if (currency && (list.currency || DEFAULT_CURRENCY) === DEFAULT_CURRENCY && !hasAmounts(list))
    list.currency = currency
}

/**
 * The player's value and wage as planning amounts, or nothing for a list in another currency:
 * there are no exchange rates to convert with.
 * @returns {{targetFee?: number, targetWage?: number}}
 */
export function currentAmounts(player, currencySymbol, list) {
  const currency = CURRENCIES[currencySymbol]
  if (!currency || currency !== (list.currency || DEFAULT_CURRENCY)) return {}
  const amount = (value) => Math.max(0, Math.round(Number(value) || 0))
  return {
    targetFee: amount(player.transferValueAmount),
    targetWage: amount(player.wageAmount * WEEKS[list.wagePeriod || 'week']),
  }
}
