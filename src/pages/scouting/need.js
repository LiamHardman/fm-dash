import { getPlayerShortPositions, getSlotExactPositions } from '../../composables/useBestXI'
import { formatCurrency, isEstimateText } from '../../utils/currencyUtils'
import { INTEREST_CHOICES } from '../../utils/interest'
import { hasNoClub } from '../../utils/playerFilter'
import { getRoleRating } from '../../utils/roleRatings'
import { OUTFIELD_POSITIONS } from '../performance/positions'

// What the Scouting page looks for, and the squad it is for. The server finds who fits
// (src/api/scouting.go).

export const MIN_AGE = 15
export const MAX_AGE = 50
export const MAX_RATING = 99
/** Contracts with fewer days left than this are worth a warning. */
const EXPIRING_DAYS = 92

export const POSITION_OPTIONS = [{ value: 'GK', label: 'Goalkeeper (GK)' }, ...OUTFIELD_POSITIONS]
const POSITION_NAMES = Object.fromEntries(
  POSITION_OPTIONS.map(({ value, label }) => [value, label.replace(/ \(.*/, '')])
)

/** "3 strikers"; without a position, "3 players". */
export function countPlayers(count, position) {
  const noun = position ? POSITION_NAMES[position].toLowerCase() : 'player'
  return `${count.toLocaleString()} ${noun}${count === 1 ? '' : 's'}`
}

export const VIEWS = [
  { value: 'upgrades', label: 'Upgrades' },
  { value: 'bargains', label: 'Bargains' },
  { value: 'wonderkids', label: 'Wonderkids' },
  { value: 'free', label: 'Free agents' },
  { value: 'scout', label: 'Ask the scout' },
]

export const TIERS = [
  { label: 'Excellent', from: 80 },
  { label: 'Great', from: 60 },
  { label: 'Good', from: 40 },
  { label: 'Fair', from: 20 },
  { label: 'Poor', from: 0 },
]

const OUTFIELD_STATS = [
  { key: 'pac', label: 'Pace' },
  { key: 'sho', label: 'Shooting' },
  { key: 'pas', label: 'Passing' },
  { key: 'dri', label: 'Dribbling' },
  { key: 'def', label: 'Defending' },
  { key: 'phy', label: 'Physical' },
]
const GOALKEEPER_STATS = [
  { key: 'gk', label: 'Goalkeeping' },
  { key: 'div', label: 'Diving' },
  { key: 'han', label: 'Handling' },
  { key: 'ref', label: 'Reflexes' },
  { key: 'kic', label: 'Kicking' },
  { key: 'spd', label: 'Speed' },
  { key: 'pos', label: 'Positioning' },
]
export const statsFor = (position) => (position === 'GK' ? GOALKEEPER_STATS : OUTFIELD_STATS)

/** The filters of "More filters", which start switched off. */
export const defaultExtras = () => ({
  gain: 1,
  stats: {},
  ratingFrom: 0,
  ratingTo: MAX_RATING,
  interest: 'possible', // the lowest level of utils/interest.js; null means any
})

export const defaultNeed = () => ({
  position: null, // null means any
  role: null,
  fee: null, // null means no limit, and 0 means free
  wage: null,
  ageFrom: MIN_AGE,
  ageTo: MAX_AGE,
  ...defaultExtras(),
  tiers: [0, 1, 2],
  soon: false,
})

/** What the managed club can spend, as limits. A budget that is 0 or not known gives none. */
export const budgetLimits = ({ transferBudget, spareWages } = {}) => ({
  fee: transferBudget > 0 ? transferBudget : null,
  wage: spareWages > 0 ? spareWages : null,
})

// ── Facts about one player ───────────────────────────────────────────────────

/** The fee in the save: 0 for a free agent, null when the player's club has set none. */
export function feeOf(player) {
  if (hasNoClub(player)) return 0
  if (player.transferValueAmount > 0) return player.transferValueAmount
  return /\d/.test(player.transfer_value || '') ? 0 : null
}

export function feeText(player, currencySymbol) {
  const fee = feeOf(player)
  if (fee === null) return 'Unknown'
  return hasNoClub(player) ? 'Free' : formatCurrency(fee, currencySymbol)
}

export const wageOf = (player) =>
  player.wageAmount > 0 || /\d/.test(player.wage || '') ? player.wageAmount : null

export function wageText(player, currencySymbol) {
  if (isEstimateText(player.wage)) return player.wage.replace(' p/w', '')
  const wage = wageOf(player)
  return wage === null ? '–' : formatCurrency(wage, currencySymbol)
}

/** Days left on the contract. The server leaves out a zero. */
export const contractDaysOf = (player) => player.contractDays ?? (player.contractEnd ? 0 : null)

export const statOf = (player, key) => player[key] || null

export function contractText(days) {
  if (days === null) return '–'
  if (days < EXPIRING_DAYS) return `${days} ${days === 1 ? 'day' : 'days'}`
  if (days < 700) return `${Math.round(days / 30.4)} mo`
  return `${Number((days / 365).toFixed(1))} yr`
}

export const surname = (name = '') => name.split(' ').slice(1).join(' ') || name

/** "+4", "0" or "−4", with a real minus sign. */
export const signed = (value) => (value > 0 ? `+${value}` : String(value).replace('-', '−'))

/** Class for a difference with one of the squad; ScoutingPage.vue has the colours. */
export const gapClass = (gap) => (gap > 0 ? 'gap-better' : gap < 0 ? 'gap-worse' : '')

// ── Offers ───────────────────────────────────────────────────────────────────

// Made anew each time, because the page edits the need it gets from them.
const relaxations = () => ({
  gain: { label: 'a smaller improvement', change: { gain: -10 } },
  fee: { label: 'any fee', change: { fee: null } },
  wage: { label: 'any wage', change: { wage: null } },
  interest: { label: 'any interest in joining', change: { interest: null } },
  age: { label: 'any age', change: { ageFrom: MIN_AGE, ageTo: MAX_AGE } },
  rating: { label: 'any rating', change: { ratingFrom: 0, ratingTo: MAX_RATING } },
  stats: { label: 'any stats', change: { stats: {} } },
  tiers: { label: 'every value score', change: { tiers: TIERS.map((_, i) => i) } },
})

/** The server's single changes that would find someone, as { label, change, count }. */
export const describeRelaxations = (found) =>
  found.map(({ key, count }) => ({ ...relaxations()[key], count }))

// ── The squad ────────────────────────────────────────────────────────────────

/** The players of a club. A name shared by clubs of several divisions needs the division. */
export function findClubPlayers(players, club, division) {
  if (!club) return []
  const named = players.filter((player) => player.club === club)
  if (!division) return named
  const exact = named.filter((player) => player.division === division)
  return exact.length > 0 ? exact : named
}

/**
 * Who plays in a position: starters and cover as the lineup has them, then the rest of the squad.
 * Each is { player, rating }, best first.
 */
export function squadDepth({ squad, layout, composition }, position, role = null) {
  const byRating = (a, b) => b.rating - a.rating
  const rate = (player) => getRoleRating(player, role, position)
  const slots = layout
    .flatMap((row) => row.positions)
    .filter((slot) => getSlotExactPositions(slot.role).includes(position))
  const entries = (from, to) =>
    slots
      .flatMap(({ id }) => (composition[id] || []).slice(from, to))
      .map(({ player, overallInRole, exactMatch }) => ({
        player,
        // Someone playing out of position has no rating in its roles.
        rating: role && exactMatch ? rate(player) : overallInRole,
      }))
      .sort(byRating)
  const starters = entries(0, 1)
  const cover = entries(1)
  const listed = new Set([...starters, ...cover].map(({ player }) => player))
  const others = squad
    .filter((player) => !listed.has(player) && getPlayerShortPositions(player).includes(position))
    .map((player) => ({ player, rating: rate(player) }))
    .sort(byRating)
  return { starters, cover, others }
}

/** One line on what a position needs most. */
export function depthNote({ starters, cover }) {
  const weakest = starters.at(-1)
  if (!weakest) return 'Nobody plays here'
  const expiring = starters.find(({ player }) => {
    const days = contractDaysOf(player)
    return days !== null && days < EXPIRING_DAYS
  })
  if (expiring) {
    const { player } = expiring
    return `${surname(player.name)}, ${player.age}, has ${contractText(contractDaysOf(player))} left`
  }
  const [best] = cover
  if (!best) return 'No cover'
  if (weakest.rating - best.rating >= 12) return `Cover is ${weakest.rating - best.rating} worse`
  if (weakest.player.age >= 32) return `${surname(weakest.player.name)} is ${weakest.player.age}`
  return `Cover: ${surname(best.player.name)}`
}

/** The positions of a formation, weakest starter first, each with its depth and note. */
export function squadStrip(lineup) {
  const positions = new Set(
    lineup.layout.flatMap((row) => row.positions).map(({ role }) => getSlotExactPositions(role)[0])
  )
  return [...positions]
    .map((position) => {
      const depth = squadDepth(lineup, position)
      return { position, ...depth, note: depthNote(depth) }
    })
    .sort((a, b) => (a.starters.at(-1)?.rating ?? 0) - (b.starters.at(-1)?.rating ?? 0))
}

// ── Limits ───────────────────────────────────────────────────────────────────

/** Round amounts for a slider, from 0 up to a maximum. The slider's last step is "Any". */
export function limitSteps(max, lowest) {
  const steps = [0]
  for (let unit = lowest; unit < max; unit *= 10) {
    for (const factor of [1, 2, 3, 5, 7.5]) {
      if (factor * unit < max) steps.push(factor * unit)
    }
  }
  return steps
}

// ── Links ────────────────────────────────────────────────────────────────────

/** The need as query parameters, leaving out whatever is at its default. */
export function needToQuery({ view, need, team, basePlayer }) {
  const range = (from, to, low, high) => (from > low || to < high ? `${from}-${to}` : null)
  const stats = Object.entries(need.stats).filter(([, min]) => min > 0)
  const query = {
    view: view === 'upgrades' ? null : view,
    position: need.position || 'any',
    role: need.role,
    fee: need.fee,
    wage: need.wage,
    age: range(need.ageFrom, need.ageTo, MIN_AGE, MAX_AGE),
    against: basePlayer?.uid,
    gain: need.gain === defaultExtras().gain ? null : need.gain,
    rating: range(need.ratingFrom, need.ratingTo, 0, MAX_RATING),
    stats: stats.map(([key, min]) => `${key}-${min}`).join(','),
    interest: need.interest === defaultExtras().interest ? null : (need.interest ?? 'any'),
    team: team?.club,
    division: team?.division,
  }
  return Object.fromEntries(
    Object.entries(query)
      .filter(([, value]) => value !== null && value !== undefined && value !== '')
      .map(([key, value]) => [key, String(value)])
  )
}

/** Reads needToQuery's parameters, ignoring any that make no sense. */
export function queryToNeed(query) {
  const amount = (text) => (/^\d+$/.test(text ?? '') ? Number(text) : null)
  const known = (options, value) => options.some((option) => option.value === value)
  const need = { fee: amount(query.fee), wage: amount(query.wage) }
  if (known(POSITION_OPTIONS, query.position)) {
    need.position = query.position
    if (query.role?.startsWith(`${query.position} - `)) need.role = query.role
  }
  const range = (text, low, high, name) => {
    const [, from, to] = (/^(\d+)-(\d+)$/.exec(text ?? '') || []).map(Number)
    if (from >= low && from <= to && to <= high) {
      need[`${name}From`] = from
      need[`${name}To`] = to
    }
  }
  range(query.age, MIN_AGE, MAX_AGE, 'age')
  range(query.rating, 0, MAX_RATING, 'rating')
  if (/^-?\d+$/.test(query.gain ?? '')) need.gain = Math.max(-10, Math.min(10, Number(query.gain)))
  if (query.interest === 'any') need.interest = null
  else if (known(INTEREST_CHOICES, query.interest)) need.interest = query.interest
  if (query.stats) {
    const known = new Set(statsFor(need.position).map(({ key }) => key))
    need.stats = Object.fromEntries(
      query.stats
        .split(',')
        .map((text) => text.split('-'))
        .filter(([key, min]) => known.has(key) && Number(min) > 0 && Number(min) <= MAX_RATING)
        .map(([key, min]) => [key, Number(min)])
    )
  }
  return {
    view: known(VIEWS, query.view) ? query.view : 'upgrades',
    need,
    anyPosition: query.position === 'any',
    against: query.against || null,
    team: query.team ? { club: query.team, division: query.division || '' } : null,
  }
}
