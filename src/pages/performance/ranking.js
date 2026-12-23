import { getNumericValue } from '../../utils/playerUtils'

/** A player's value for a stat, or null when there is none or they have not played. */
export function readStat(player, key) {
  if (player.performanceStatsNumeric?.Mins === 0) return null
  return getNumericValue(player.performanceStatsNumeric?.[key] ?? player.attributes?.[key])
}

// Best first: the highest value, or the lowest for stats such as goals conceded.
const bestFirst = (stat) => (stat.lowerIsBetter ? (a, b) => a - b : (a, b) => b - a)

const withStat = (players, stat) =>
  players
    .map((player) => ({ player, value: readStat(player, stat.key) }))
    .filter(({ value }) => value !== null)

/** The players who have the stat, best first, as { player, value }. */
export function rankPlayers(players, stat) {
  const order = bestFirst(stat)
  return withStat(players, stat).sort((a, b) => order(a.value, b.value))
}

/**
 * Percentile (0-100, higher is better) of every player for each stat. Tied players share
 * the middle of the range they cover.
 * @returns {Map<Object, Object<string, number>>} Percentiles by stat key, by player
 */
export function percentilesByPlayer(players, stats) {
  const result = new Map(players.map((player) => [player, {}]))
  for (const stat of stats) {
    const ranked = rankPlayers(players, stat)
    for (let start = 0; start < ranked.length; ) {
      let end = start + 1
      while (end < ranked.length && ranked[end].value === ranked[start].value) end++
      const percentile = Math.round(100 * (1 - (start + end) / 2 / ranked.length))
      for (let i = start; i < end; i++) result.get(ranked[i].player)[stat.key] = percentile
      start = end
    }
  }
  return result
}

/**
 * The mean of a player's percentiles, or null when one is missing: saves record only some stats
 * for many players, and a mean over the few they have would not compare with the others.
 */
export function averagePercentile(percentiles, stats) {
  const values = stats.map((stat) => percentiles?.[stat.key])
  if (values.length === 0 || values.includes(undefined)) return null
  return Math.round(values.reduce((sum, value) => sum + value, 0) / values.length)
}

/** Whether any of the players has the stat: not every import has every stat. */
export const hasStat = (players, stat) =>
  players.some((player) => readStat(player, stat.key) !== null)

export function formatStat(stat, value) {
  if (value === null || value === undefined) return '–'
  if (stat.unit === '%') return `${Math.round(value)}%`
  return stat.unit ? value.toFixed(2) : value.toLocaleString()
}

/** Round axis values between two bounds. */
export function axisTicks(low, high, count = 5) {
  const rough = (high - low) / count
  if (!(rough > 0)) return [low]
  const magnitude = 10 ** Math.floor(Math.log10(rough))
  const step = [1, 2, 5, 10].map((m) => m * magnitude).find((s) => s >= rough * 0.999)
  const ticks = []
  for (let i = Math.ceil(low / step); i * step <= high + step / 1e6; i++) {
    ticks.push(Number((i * step).toFixed(6)))
  }
  return ticks
}
