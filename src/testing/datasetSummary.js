import { HIDDEN_ATTRIBUTES } from '../utils/hiddenAttributes'
import { attributeFilterKey, FM_ATTRIBUTE_KEYS } from '../utils/playerFilter'

const FIELDS = {
  ...{ minOverall: 'Overall', minCA: 'ca', minPA: 'pa', minTotalStats: 'totalStats' },
  ...{ minCondition: 'condition', minSharpness: 'sharpness' },
  ...Object.fromEntries(
    [
      ...['pac', 'sho', 'pas', 'dri', 'def', 'phy', 'mbr'],
      ...['gk', 'div', 'han', 'ref', 'kic', 'spd', 'pos'],
    ].map((field) => [`min${field.toUpperCase()}`, field])
  ),
}

/** The summary that the server gives of a few players (src/api/dataset_summary.go). */
export function summaryOf(players) {
  const some = (test) => players.some(test)
  const names = (read) => [...new Set(players.map(read).filter(Boolean))].sort()
  const values = players.map((p) => p.transferValueAmount || 0)
  const stats = {}
  for (const key of new Set(players.flatMap((p) => Object.keys(p.performanceStatsNumeric ?? {})))) {
    const sorted = players
      .map((p) => p.performanceStatsNumeric?.[key])
      .filter(Number.isFinite)
      .sort((a, b) => a - b)
    const at = (share) => sorted[Math.round((sorted.length - 1) * share)]
    if (sorted.length) stats[key] = { low: at(0.01), high: at(0.99) }
  }
  return {
    playerCount: players.length,
    currencySymbol: '£',
    clubs: names((p) => p.club),
    nationalities: names((p) => p.nationality),
    divisions: names((p) => p.division),
    personalities: names((p) => p.personality),
    mediaHandlings: names((p) => p.media_handling),
    minTransferValue: Math.min(...values),
    maxTransferValue: Math.max(...values),
    maxWage: Math.max(...players.map((p) => p.wageAmount || 0)),
    contracts: some((p) => p.contractDays || p.contractEnd),
    saveCa: some((p) => p.saveCa > 0),
    pa: some((p) => p.pa > 0),
    inf: some((p) => p.saveCa > 0) && some((p) => p.inf),
    ratings: Object.keys(FIELDS).filter((key) => some((p) => p[FIELDS[key]])),
    attributes: FM_ATTRIBUTE_KEYS.filter((key) => some((p) => key in (p.attributes ?? {}))).map(
      attributeFilterKey
    ),
    numericAttributes: [
      ...new Set(players.flatMap((p) => Object.keys(p.numericAttributes ?? {}))),
    ].sort(),
    hiddenAttributes: HIDDEN_ATTRIBUTES.filter((name) =>
      some((p) => name in (p.hiddenAttributes ?? {}))
    ),
    stats,
  }
}
