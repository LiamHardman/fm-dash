/**
 * The star rating (0-5, in halves) of a 0-100 team rating. Shared by every page that shows
 * team stars, so the same club always gets the same stars.
 * @param {number} overall
 */
export function getStarRating(overall) {
  if (!overall) return 0

  if (overall >= 85) return 5
  if (overall >= 82) return 4.5
  if (overall >= 78) return 4
  if (overall >= 74) return 3.5
  if (overall >= 70) return 3
  if (overall >= 67) return 2.5
  if (overall >= 64) return 2
  if (overall >= 60) return 1.5
  if (overall >= 55) return 1
  if (overall >= 50) return 0.5
  return 0
}

/**
 * How much of one star to fill for a rating: 'full', 'half' or 'empty'.
 * @param {number} overall
 * @param {number} position 1 for the first star
 */
export function getStarFill(overall, position) {
  const rating = getStarRating(overall)
  if (position <= rating) return 'full'
  return position - rating === 0.5 ? 'half' : 'empty'
}
