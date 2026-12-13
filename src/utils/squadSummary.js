// Squad-level figures for the My Team page, from players as playerStore normalises them.

import { splitInfCodes } from './infFlags.js'

const sum = (players, read) => players.reduce((total, player) => total + (read(player) || 0), 0)

/** Size, average age (undefined when no age is known), total transfer value and weekly wages. */
export function squadTotals(players) {
  const ages = players.map((player) => Number(player.age)).filter((age) => age > 0)
  return {
    size: players.length,
    averageAge: ages.length ? ages.reduce((a, b) => a + b, 0) / ages.length : undefined,
    totalValue: sum(players, (player) => player.transferValueAmount),
    wageBill: sum(players, (player) => player.wageAmount),
  }
}

const stat = (player, key) => player.performanceStatsNumeric?.[key] ?? 0
// FM exports goals and assists per 90 minutes only. Two decimals over a season's minutes
// recover the exact count.
const countFromPer90 = (key) => (player) =>
  Math.round((stat(player, key) * stat(player, 'Mins')) / 90)

const LEADER_CATEGORIES = [
  { key: 'goals', label: 'Goals', read: countFromPer90('Gls/90') },
  { key: 'assists', label: 'Assists', read: countFromPer90('Asts/90') },
  {
    key: 'rating',
    label: 'Average rating',
    read: (player) => stat(player, 'Av Rat'),
    format: (value) => value.toFixed(2),
    regularsOnly: true,
  },
  {
    key: 'minutes',
    label: 'Minutes played',
    read: (player) => stat(player, 'Mins'),
    format: (value) => value.toLocaleString(),
  },
]

/**
 * The squad's best player in each season category, leaving out categories nobody has scored
 * in. Average rating only counts players with a quarter of the squad's most minutes, so one
 * good substitute appearance can't top it.
 * @returns {Array<{key: string, label: string, player: object, value: string}>}
 */
export function seasonLeaders(players) {
  const mostMinutes = Math.max(0, ...players.map((player) => stat(player, 'Mins')))
  const leaders = []
  for (const { key, label, read, format = String, regularsOnly } of LEADER_CATEGORIES) {
    let best
    let bestValue = 0
    for (const player of players) {
      if (regularsOnly && stat(player, 'Mins') < mostMinutes / 4) continue
      const value = read(player)
      if (value > bestValue) {
        best = player
        bestValue = value
      }
    }
    if (best) leaders.push({ key, label, player: best, value: format(bestValue) })
  }
  return leaders
}

const AVAILABILITY_GROUPS = [
  { code: 'Inj', label: 'Injured', icon: 'healing', color: 'negative' },
  { code: 'Sus', label: 'Suspended', icon: 'block', color: 'negative' },
  { code: 'Loa', label: 'Listed for loan', icon: 'swap_horiz', color: 'warning' },
  { code: 'Lst', label: 'Transfer listed', icon: 'sell', color: 'warning' },
]

/** Players grouped by the FM info flags that affect selection; empty groups are left out. */
export function squadAvailability(players) {
  return AVAILABILITY_GROUPS.map((group) => ({
    ...group,
    players: players
      .filter((player) => splitInfCodes(player.inf).includes(group.code))
      .sort((a, b) => b.Overall - a.Overall),
  })).filter((group) => group.players.length > 0)
}

const CONTRACT_WARNING_DAYS = 365

/** Whether the import carried contract dates: save imports made before they were read don't. */
export function hasContractDates(players) {
  return players.some((player) => player.contractEnd)
}

/** Players whose contract ends within 12 months of the save's date, soonest first. */
export function expiringContracts(players) {
  return players
    .filter((p) => p.contractEnd && (p.contractDays ?? 0) <= CONTRACT_WARNING_DAYS)
    .sort((a, b) => (a.contractDays ?? 0) - (b.contractDays ?? 0) || b.Overall - a.Overall)
}

/** The squad split by the club team each player is in; null when the import doesn't say. */
export function squadByTeam(players) {
  const firstTeam = players.filter((player) => player.teamSlot === 1)
  const others = players.filter((player) => player.teamSlot > 1)
  return firstTeam.length && others.length ? { firstTeam, others } : null
}

export const PROSPECT_MAX_AGE = 21

/** The young players with the most true PA who still have room to grow (save imports only). */
export function topProspects(players, limit = 5) {
  return players
    .filter((p) => p.saveCa > 0 && p.pa > p.saveCa && p.age > 0 && p.age <= PROSPECT_MAX_AGE)
    .sort((a, b) => b.pa - a.pa || a.age - b.age)
    .slice(0, limit)
}
