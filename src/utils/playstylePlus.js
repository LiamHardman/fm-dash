import { PLAYSTYLE_PLUS_BASELINES } from './playstylePlusBaselines.js'

// The Playstyle+ of a card is the one its player stands out in most, compared with good players
// of the same position. A player has to be good at it too: see qualifies().

// Below this Overall a card has no Playstyle+, whatever its attributes.
export const MINIMUM_OVERALL = 65
// Players from this Overall on are the good ones that the baselines describe.
export const BASELINE_OVERALL = 75
// Of the 1-20 attributes behind a badge: the weighted average, or the value of a single one.
const MINIMUM_AVERAGE = 16
const MINIMUM_SINGLE = 17
// No attribute behind a badge may be lower, however good the others are.
const MINIMUM_ATTRIBUTE = 14
// How many standard deviations above good players of the position a player has to be.
const MINIMUM_STANDOUT = 1
// A badge that is typical of the position wins from one that is merely possible.
const CORE_BONUS = 0.4

// Card positions, grouped as the baselines are.
const POSITION_GROUPS = {
  GK: 'GK',
  CB: 'CB',
  RB: 'FB',
  LB: 'FB',
  RWB: 'FB',
  LWB: 'FB',
  CDM: 'DM',
  CM: 'CM',
  CAM: 'AM',
  RM: 'W',
  LM: 'W',
  RW: 'W',
  LW: 'W',
  ST: 'ST',
}

// `weights` are the FM attributes behind a badge. Only players of the `core` and `possible`
// position groups can have it. Equal players get the badge listed first. `minimum` replaces the
// usual minimum average, and `least` the minimum of single attributes.
const badge = (id, weights, core, possible = '', extra = {}) => ({
  id,
  weights: Object.entries(weights),
  core: core.split(' ').filter(Boolean),
  possible: possible.split(' ').filter(Boolean),
  ...extra,
})

export const PLAYSTYLE_PLUS_RULES = [
  badge('finesse-shot', { Fin: 1, Tec: 1, Lon: 1 }, 'ST W AM', 'CM'),
  badge('chip-shot', { Fin: 2, Cmp: 1, Tec: 1 }, 'ST', 'AM W'),
  badge('power-shot', { Lon: 2, Fin: 1 }, 'AM ST CM', 'DM W'),
  badge('low-driven-shot', { Fin: 2, Cmp: 1 }, 'ST', 'W AM'),
  badge('dead-ball', { Fre: 1 }, 'W AM CM', 'ST DM FB CB', { minimum: 18 }),
  badge('precision-header', { Hea: 2, Jum: 1 }, 'ST CB'),
  badge('acrobatic', { Agi: 1, Tec: 1, Fin: 1 }, 'ST', 'AM W'),
  badge('game-changer', { Fla: 1, Fin: 1, Tec: 1 }, 'ST AM W'),
  badge('incisive-pass', { Pas: 1, Vis: 1 }, 'AM CM', 'W'),
  badge('long-ball-pass', { Pas: 1, Vis: 1 }, 'DM CB', 'FB'),
  badge('pinged-pass', { Pas: 2, Tec: 1 }, 'CM DM', 'CB AM FB'),
  badge('tiki-taka', { Pas: 1, Fir: 1, Dec: 1, Tea: 1 }, 'CM DM', 'AM'),
  badge('whipped-pass', { Cro: 1 }, 'W FB'),
  badge('inventive', { Fla: 1, Vis: 1, Tec: 1, Pas: 1 }, 'AM W', 'CM'),
  badge('jockey', { Mar: 1, Pos: 1, Agi: 1 }, 'FB CB', 'DM'),
  badge('block', { Pos: 1, Bra: 1, Ant: 1, Mar: 1 }, 'CB', 'DM FB'),
  badge('intercept', { Ant: 1, Pos: 1, Dec: 1 }, 'DM CB', 'FB CM'),
  badge('anticipate', { Tck: 2, Ant: 1 }, 'CB DM FB', 'CM'),
  badge('slide-tackle', { Tck: 2, Agg: 1, Bra: 1 }, 'FB CB DM', 'CM'),
  badge('aerial-fortress', { Jum: 1, Str: 1, Hea: 1 }, 'CB', 'DM FB ST'),
  badge('technical', { Dri: 2, Agi: 1, Tec: 1 }, 'W AM', 'CM ST FB'),
  badge('rapid', { Pac: 2, Acc: 1, Dri: 1 }, 'W FB ST', 'AM CB', {
    minimum: 16.5,
    least: { Pac: 17 },
  }),
  badge('first-touch', { Fir: 2, Tec: 1 }, 'ST AM CM', 'W DM'),
  badge('trickster', { Fla: 1, Dri: 1 }, 'W AM', 'ST'),
  badge('press-proven', { Bal: 1, Cmp: 1, Dri: 1, Fir: 1 }, 'CM DM', 'AM W FB'),
  badge('quick-step', { Acc: 2, Agi: 1 }, 'W ST FB', 'AM CM CB', {
    minimum: 17,
    least: { Acc: 17 },
  }),
  badge('relentless', { Wor: 1, Sta: 1 }, 'CM DM FB', 'W AM ST CB', { minimum: 16.5 }),
  badge('bruiser', { Str: 1, Agg: 1 }, 'CB', 'DM FB CM'),
  badge('enforcer', { Str: 2, Bal: 1 }, 'ST'),
  // Only for those who qualify for nothing else.
  badge('long-throw', { 'L Th': 1 }, 'FB', 'W CB', { last: true }),
  badge('rush-out', { '1v1': 2, TRO: 1 }, 'GK'),
  badge('cross-claimer', { Aer: 1, Cmd: 1, Han: 1 }, 'GK'),
  badge('deflector', { Ref: 1, Han: 1, Pos: 1 }, 'GK'),
  badge('far-reach', { Ref: 1, Agi: 1, Jum: 1 }, 'GK'),
  badge('footwork', { '1v1': 2, Ref: 1 }, 'GK'),
  badge('far-throw', { Thr: 1 }, '', 'GK'),
  badge('pinged-pass', { Pas: 1, Tec: 1, Kic: 1 }, '', 'GK'),
  badge('long-ball-pass', { Kic: 1, Pas: 1, Vis: 1 }, '', 'GK'),
]

/** The weighted average of the attributes behind a badge, or undefined if one is unknown. */
export function badgeAverage({ weights }, read) {
  let sum = 0
  let total = 0
  for (const [key, weight] of weights) {
    const value = read(key)
    if (value === undefined) return undefined
    sum += value * weight
    total += weight
  }
  return sum / total
}

/** The rules a player of this card position can qualify for, with their position group. */
export function rulesForPosition(position) {
  const group = POSITION_GROUPS[position]
  return {
    group,
    rules: PLAYSTYLE_PLUS_RULES.filter(
      ({ core, possible }) => core.includes(group) || possible.includes(group)
    ),
  }
}

function attributeReader(player) {
  // Only read FM attribute maps: top-level pac/pas/etc. are card stats (0–99).
  const attributes = {
    ...player.attributes,
    ...player.numeric_attributes,
    ...player.numericAttributes,
  }
  return (key) => {
    const raw = attributes[key]
    if (
      raw == null ||
      (typeof raw !== 'number' && typeof raw !== 'string') ||
      String(raw).trim() === ''
    )
      return undefined
    const value = Number(raw)
    return Number.isFinite(value) && value >= 1 && value <= 20 ? value : undefined
  }
}

const qualifies = ({ weights, minimum, least }, average, read) =>
  average >= (minimum ?? (weights.length === 1 ? MINIMUM_SINGLE : MINIMUM_AVERAGE)) &&
  weights.every(([key]) => read(key) >= (least?.[key] ?? MINIMUM_ATTRIBUTE))

/** Every badge the player qualifies for, the one they stand out in most first. */
export function rankPlaystylePlus(player, position) {
  const read = attributeReader(player)
  const { group, rules } = rulesForPosition(position)
  const ranked = []
  for (const rule of rules) {
    const average = badgeAverage(rule, read)
    if (average === undefined || !qualifies(rule, average, read)) continue
    const [mean, deviation] = PLAYSTYLE_PLUS_BASELINES[group][rule.id]
    const standout = (average - mean) / deviation
    if (standout < MINIMUM_STANDOUT) continue
    ranked.push({
      id: rule.id,
      last: Boolean(rule.last),
      score: standout + (rule.core.includes(group) ? CORE_BONUS : 0),
    })
  }
  return ranked.sort((a, b) => a.last - b.last || b.score - a.score)
}

/**
 * The Playstyle+ of a player, by the card position they play best, or undefined. A player whose
 * Overall is unknown isn't held to the minimum.
 */
export function selectPlaystylePlus(
  player,
  { position, overall, minimumOverall = MINIMUM_OVERALL } = {}
) {
  if (overall != null && Number(overall) < minimumOverall) return undefined
  return rankPlaystylePlus(player, position)[0]?.id
}
