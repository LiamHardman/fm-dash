import { getPlayerShortPositions, getSlotExactPositions } from '../../composables/useBestXI'
import { formatCurrency } from '../../utils/currencyUtils'
import { hasNoClub } from '../../utils/playerFilter'
import { getRoleRating } from '../../utils/roleRatings'
import { OUTFIELD_POSITIONS } from '../performance/positions'

// What the Scouting page looks for, and who fits. Plain functions, so that every view agrees.

export const MIN_AGE = 15
export const MAX_AGE = 50
export const MAX_RATING = 99
/** Contracts with fewer days left than this are worth a warning. */
const EXPIRING_DAYS = 92
const SOON_DAYS = 183
const WONDERKID_AGE = 21
const WONDERKIDS_PER_AGE = 10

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

// ── Value for money ──────────────────────────────────────────────────────────

// Typical fee per rating point, in millions.
const TYPICAL_FEES = [
  [85, 1.2],
  [80, 0.8],
  [75, 0.5],
  [70, 0.3],
  [65, 0.2],
  [60, 0.15],
  [0, 0.1],
]
const RATING_WEIGHTS = [
  [80, 1.2],
  [70, 1],
  [60, 0.9],
  [55, 0.8],
  [0, 0.6],
]
const lookUp = (table, rating) => table.find(([from]) => rating >= from)[1]
// Players below this are cheap whatever they are like, so they do not set the scale.
const LOWEST_VALUED_RATING = 55

// The formula of the bargain hunter on the server (processBargainHunter), before scaling.
function rawValue(player) {
  const fee = feeOf(player)
  const rating = player.Overall
  if (!fee || !rating) return null
  const perPoint = fee / 1e6 / rating
  const typical = lookUp(TYPICAL_FEES, rating)
  const bonus = perPoint < typical * 0.7 ? 1.3 : perPoint < typical * 0.85 ? 1.15 : 1
  return (rating / (Math.log10(perPoint + 1) + 1)) * lookUp(RATING_WEIGHTS, rating) * bonus
}

/**
 * A function giving a player's value score, 0 to 100, or null without a fee. The scale comes from
 * the whole market, so a player keeps the same score whatever the filters are.
 */
export function createValueScorer(market) {
  let low = Number.POSITIVE_INFINITY
  let high = Number.NEGATIVE_INFINITY
  for (const player of market) {
    if (player.Overall < LOWEST_VALUED_RATING) continue
    const value = rawValue(player)
    if (value === null) continue
    if (value < low) low = value
    if (value > high) high = value
  }
  return (player) => {
    const value = rawValue(player)
    if (value === null || low > high) return null
    if (low === high) return 100
    return Math.round(Math.min(1, Math.max(0, (value - low) / (high - low))) * 100)
  }
}

export const tierOf = (value) => TIERS.findIndex(({ from }) => value >= from)

// ── Who fits ─────────────────────────────────────────────────────────────────

/** The players who can play a position, each as { player, rating, value }. */
export function rateCandidates(players, { position, role }, scoreValue) {
  const candidates = []
  for (const player of players) {
    if (position && !getPlayerShortPositions(player).includes(position)) continue
    const rating = position ? getRoleRating(player, role, position) : player.Overall || 0
    candidates.push({ player, rating, value: scoreValue(player) })
  }
  return candidates
}

/** The filters every view shares, as one test. `skip` leaves one of them out. */
export function createNeedFilter(need, skip) {
  const checks = []
  if (need.fee !== null && skip !== 'fee') {
    checks.push(({ player }) => {
      const fee = feeOf(player)
      return fee !== null && fee <= need.fee
    })
  }
  if (need.wage !== null && skip !== 'wage') {
    checks.push(({ player }) => player.wageAmount <= need.wage)
  }
  if ((need.ageFrom > MIN_AGE || need.ageTo < MAX_AGE) && skip !== 'age') {
    checks.push(({ player }) => player.age >= need.ageFrom && player.age <= need.ageTo)
  }
  if ((need.ratingFrom > 0 || need.ratingTo < MAX_RATING) && skip !== 'rating') {
    checks.push(({ rating }) => rating >= need.ratingFrom && rating <= need.ratingTo)
  }
  const minimums = skip === 'stats' ? [] : Object.entries(need.stats).filter(([, min]) => min > 0)
  if (minimums.length > 0) {
    checks.push(({ player }) => minimums.every(([key, min]) => player[key] >= min))
  }
  return (candidate) => checks.every((check) => check(candidate))
}

// The share of their room to grow (PA − CA) that players up to an age still realise, and how much
// CA makes a rating point. As on the server: potentialRealisation and projectedOverall.
const REALISED_GROWTH = [
  [18, 0.8],
  [20, 0.7],
  [WONDERKID_AGE, 0.55],
]
const CA_PER_RATING_POINT = 3

/**
 * The rating a wonderkid is expected to reach; today's rating where the PA is unknown. It counts
 * whether or not Settings shows CA and PA.
 */
function projectedRating({ player, rating }) {
  const { age, ca, pa } = player
  if (!(ca > 0 && pa > ca)) return rating
  const [, share] = REALISED_GROWTH.find(([upTo]) => age <= upTo)
  return rating + Math.round(((pa - ca) * share) / CA_PER_RATING_POINT)
}

function pickWonderkids(candidates) {
  const byAge = new Map()
  for (const candidate of candidates) {
    const { age } = candidate.player
    if (!(age > 0 && age <= WONDERKID_AGE)) continue
    if (!byAge.has(age)) byAge.set(age, [])
    byAge.get(age).push({ ...candidate, projected: projectedRating(candidate) })
  }
  return [...byAge.values()].flatMap((peers) => {
    const best = peers
      .sort((a, b) => b.projected - a.projected || b.rating - a.rating)
      .slice(0, WONDERKIDS_PER_AGE)
    const mean = best.reduce((sum, { projected }) => sum + projected, 0) / best.length
    return best.map((candidate) => ({
      ...candidate,
      peer: Math.round(candidate.projected - mean),
    }))
  })
}

/**
 * The candidates that belong in a view, in no particular order.
 * @param {string} view A value of VIEWS
 * @param {Object[]} candidates Candidates that fit the shared filters
 * @param {number|null} baseRating Rating of the player to improve on
 */
export function pickView(view, candidates, need, baseRating, skip) {
  if (view === 'upgrades') {
    if (!need.position) return []
    if (baseRating === null || skip === 'gain') return candidates
    return candidates.filter(({ rating }) => rating - baseRating >= need.gain)
  }
  if (view === 'bargains') {
    return candidates.filter(
      ({ value }) => value !== null && (skip === 'tiers' || need.tiers.includes(tierOf(value)))
    )
  }
  if (view === 'wonderkids') return pickWonderkids(candidates)
  if (view === 'free') {
    return candidates.filter(({ player }) => {
      if (hasNoClub(player)) return true
      if (!need.soon) return false
      const days = contractDaysOf(player)
      return days !== null && days <= SOON_DAYS
    })
  }
  return []
}

export const SORT_KEYS = {
  name: ({ player }) => player.name,
  age: ({ player }) => player.age || null,
  rating: ({ rating }) => rating,
  mbr: ({ player }) => player.mbr || null,
  fee: ({ player }) => feeOf(player),
  wage: ({ player }) => wageOf(player),
  contract: ({ player }) => contractDaysOf(player),
  value: ({ value }) => value,
  peer: ({ peer }) => peer,
}

/** Sorted copy. Unknown values come last either way, and ties go to the better, cheaper player. */
export function sortCandidates(candidates, { key, descending }) {
  const read = SORT_KEYS[key]
  const direction = descending ? -1 : 1
  return [...candidates].sort((a, b) => {
    const [x, y] = [read(a), read(b)]
    if (x !== y) {
      if (x === null || y === null) return x === null ? 1 : -1
      return direction * (typeof x === 'string' ? x.localeCompare(y) : x - y)
    }
    const fee = (candidate) => feeOf(candidate.player) ?? Number.POSITIVE_INFINITY
    return b.rating - a.rating || (fee(a) < fee(b) ? -1 : fee(a) > fee(b) ? 1 : 0)
  })
}

// Made anew each time, because the page edits the need it gets from them.
const relaxations = () => ({
  gain: { label: 'a smaller improvement', change: { gain: -10 } },
  fee: { label: 'any fee', change: { fee: null } },
  wage: { label: 'any wage', change: { wage: null } },
  age: { label: 'any age', change: { ageFrom: MIN_AGE, ageTo: MAX_AGE } },
  rating: { label: 'any rating', change: { ratingFrom: 0, ratingTo: MAX_RATING } },
  stats: { label: 'any stats', change: { stats: {} } },
  tiers: { label: 'every value score', change: { tiers: TIERS.map((_, i) => i) } },
})

/** The single changes that would find someone, as { label, change, count }. */
export function findRelaxations(view, candidates, need, baseRating) {
  return Object.values(relaxations())
    .map(({ label, change }) => {
      const relaxed = { ...need, ...change }
      const fitting = candidates.filter(createNeedFilter(relaxed))
      return { label, change, count: pickView(view, fitting, relaxed, baseRating).length }
    })
    .filter(({ count }) => count > 0)
}

// ── The squad ────────────────────────────────────────────────────────────────

/** The players of a club. A name shared by clubs of several divisions needs the division. */
export function findClubPlayers(players, club, division) {
  if (!club) return []
  const named = players.filter((player) => player.club === club)
  if (!division) return named
  const exact = named.filter((player) => player.division === division)
  return exact.length > 0 ? exact : named
}

/** Everyone except the squad. The squad may come from another file, with ids of its own. */
export function findMarket(players, squad) {
  if (squad.length === 0) return players
  const own = new Set(squad)
  const identity = ({ name, position, club }) => `${name}|${position}|${club}`
  const known = new Set(squad.map(identity))
  return players.filter((player) => !own.has(player) && !known.has(identity(player)))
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

export const maxOf = (players, field) =>
  players.reduce((max, player) => Math.max(max, player[field] || 0), 0)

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
