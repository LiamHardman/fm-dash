// The player table is drawn at its normal size up to this much room, a little more than a
// 1080p monitor gives it, and grows in proportion beyond that. These are CSS px: a 4K monitor
// with the system's display scaling at 125% has 3072 x 1728 of them, not 3840 x 2160.
const BASE_TABLE_WIDTH = 1850
const BASE_WINDOW_HEIGHT = 1040
const MAX_SCALE = 2
// Coarse steps, so that resizing the window doesn't resize the table on every pixel.
const STEP = 0.05

// The user's own adjustment on top of that, as a percentage (Settings > Appearance).
export const DEFAULT_TABLE_SIZE = 100
export const MIN_TABLE_SIZE = 50
export const MAX_TABLE_SIZE = 150

/** A usable table size from a stored or picked one; the default when it isn't a number. */
export function clampTableSize(percent) {
  const size = Number.parseInt(percent, 10)
  if (Number.isNaN(size)) return DEFAULT_TABLE_SIZE
  return Math.min(Math.max(size, MIN_TABLE_SIZE), MAX_TABLE_SIZE)
}

/**
 * How much to enlarge the player table on a high-resolution screen. Both directions must have
 * room: an ultrawide monitor is short of rows, and a narrow table on a 4K one of columns.
 */
export function tableScale(tableWidth, windowHeight) {
  const room = Math.min(tableWidth / BASE_TABLE_WIDTH, windowHeight / BASE_WINDOW_HEIGHT)
  const stepped = Math.floor(room / STEP + 1e-6) * STEP
  return Number(Math.min(Math.max(stepped, 1), MAX_SCALE).toFixed(2))
}
