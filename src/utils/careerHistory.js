// Career history display helpers: the seasons GET /api/career-history/{datasetId}/{uid}
// returns (src/api/career_history.go), summarised for PlayerDetailDialog.

/** "2047/48", or "Current" for the current season (year 0). */
export function seasonLabel(season) {
  if (season.current || !season.year) return 'Current'
  return `${season.year}/${String((season.year + 1) % 100).padStart(2, '0')}`
}

/** What the season's club column shows. */
export function seasonClub(season) {
  if (season.unattributed) return 'Unknown team'
  if (!season.club) return 'Without club'
  return season.teamSlot > 1 ? `${season.club} (${ordinal(season.teamSlot)} team)` : season.club
}

const ordinal = (n) => {
  const tens = n % 100
  if (tens >= 11 && tens <= 13) return `${n}th`
  return `${n}${{ 1: 'st', 2: 'nd', 3: 'rd' }[n % 10] ?? 'th'}`
}

/** A season's (or total's) average rating from its rating sum, or null without rated games. */
export function averageRating({ ratingSum, rated }) {
  return rated > 0 ? Math.round((ratingSum / 10 / rated) * 100) / 100 : null
}

const appearances = (season) => season.apps + season.subs

/** Oldest first, the current season last. */
export function chronological(seasons) {
  return [...seasons].sort((a, b) => (a.year || Infinity) - (b.year || Infinity))
}

function totals(seasons) {
  const sum = { apps: 0, subs: 0, goals: 0, assists: 0, minutes: 0, ratingSum: 0, rated: 0 }
  for (const season of seasons) for (const key of Object.keys(sum)) sum[key] += season[key] ?? 0
  return { ...sum, appearances: sum.apps + sum.subs, averageRating: averageRating(sum) }
}

/**
 * Career totals for the summary pane: club seasons only (minutes without a team are left out),
 * and each club the player appeared for or was registered at, in the order they joined.
 */
export function summariseCareer(seasons) {
  const ordered = chronological(seasons)
  const club = ordered.filter((s) => !s.unattributed)
  const clubs = []
  const byName = new Map()
  for (const season of club) {
    if (!season.club) continue
    let entry = byName.get(season.club)
    if (!entry) {
      entry = { club: season.club, from: season, to: season, appearances: 0, goals: 0 }
      byName.set(season.club, entry)
      clubs.push(entry)
    }
    entry.to = season
    entry.appearances += appearances(season)
    entry.goals += season.goals
  }
  return {
    club: totals(club),
    clubs: clubs.map((entry) => ({
      club: entry.club,
      span: clubSpan(entry.from, entry.to),
      appearances: entry.appearances,
      goals: entry.goals,
    })),
  }
}

function clubSpan(from, to) {
  const first = from.year ? String(from.year) : 'Current'
  const last = to.current || !to.year ? 'now' : String(to.year + 1)
  return first === 'Current' ? 'Current' : `${first}–${last}`
}

/**
 * Season rows for the breakdown table, newest season first (a season's rows keep their
 * order), each with its label and rating.
 */
export function seasonRows(seasons) {
  return [...seasons]
    .sort((a, b) => (b.year || Number.MAX_SAFE_INTEGER) - (a.year || Number.MAX_SAFE_INTEGER))
    .map((season) => ({
      ...season,
      label: seasonLabel(season),
      clubLabel: seasonClub(season),
      appearances: appearances(season),
      averageRating: averageRating(season),
    }))
}
