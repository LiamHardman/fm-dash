// The file formats a card can be downloaded in. JPEG is not one of them: cards have transparent edges.

export const CARD_FORMATS = [
  { value: 'webp', label: 'WebP' },
  { value: 'png', label: 'PNG' },
]
export const DEFAULT_CARD_FORMAT = 'webp'

// WebP quality, as a percentage. PNG is always lossless, so it has none.
export const DEFAULT_CARD_QUALITY = 90
export const MIN_CARD_QUALITY = 50
export const MAX_CARD_QUALITY = 100

/** A known card format; the default for anything else. */
export function cardFormat(value) {
  return CARD_FORMATS.some((format) => format.value === value) ? value : DEFAULT_CARD_FORMAT
}

/** A usable quality from a stored or picked one; the default when it isn't a number. */
export function clampCardQuality(percent) {
  const quality = Number.parseInt(percent, 10)
  if (Number.isNaN(quality)) return DEFAULT_CARD_QUALITY
  return Math.min(Math.max(quality, MIN_CARD_QUALITY), MAX_CARD_QUALITY)
}

/**
 * The file extension for a card image. It comes from the blob, not from the format asked for:
 * browsers that cannot write WebP (Safari) produce a PNG instead.
 */
export function cardExtension(blob) {
  return blob?.type === 'image/webp' ? 'webp' : 'png'
}
