/**
 * Rebuilding a player's raw attribute text from a player list.
 *
 * The player list (GET /api/players/{id} and the upload response) does not repeat each player's
 * raw attribute strings. Instead the envelope carries `attributeFormats` (per stat column: how a
 * value renders as text) and each player a sparse `rawAttributes`: every text the rules below
 * cannot reproduce, and null for a value that has no raw text. Rebuilding with these rules gives
 * exactly the strings of the export.
 */

/**
 * Renders a stat value as the export wrote it: `toFixed(decimals)`, thousands commas in the
 * whole part when `commas` is set, then a `%` when `percent` is set.
 * @param {number} value
 * @param {{decimals?: number, percent?: boolean, commas?: boolean}} format
 * @returns {string}
 */
export function renderStat(value, format) {
  let text = value.toFixed(format.decimals ?? 0)
  if (format.commas) {
    const negative = text.startsWith('-')
    const body = negative ? text.slice(1) : text
    const dot = body.indexOf('.')
    const whole = dot < 0 ? body : body.slice(0, dot)
    const fraction = dot < 0 ? '' : body.slice(dot)
    text = `${negative ? '-' : ''}${whole.replace(/\B(?=(\d{3})+(?!\d))/g, ',')}${fraction}`
  }
  if (format.percent) {
    text += '%'
  }
  return text
}

/**
 * Rebuilds a listed player's raw attribute text: each stat rendered with its format (String(v)
 * when it has none), then each numeric attribute as String(v), then the player's rawAttributes
 * applied (a string replaces the rebuilt text, null removes the key).
 * @param {object} player a player as listed
 * @param {Record<string, {decimals?: number, percent?: boolean, commas?: boolean}>} [attributeFormats]
 * @returns {Record<string, string>}
 */
export function rebuildAttributes(player, attributeFormats) {
  const attributes = {}
  const stats = player.performanceStatsNumeric || {}
  for (const key in stats) {
    const format = attributeFormats?.[key]
    attributes[key] = format ? renderStat(stats[key], format) : String(stats[key])
  }
  const numeric = player.numericAttributes || {}
  for (const key in numeric) {
    attributes[key] = String(numeric[key])
  }
  const raw = player.rawAttributes
  if (raw) {
    for (const key in raw) {
      if (raw[key] === null) {
        delete attributes[key]
      } else {
        attributes[key] = raw[key]
      }
    }
  }
  return attributes
}
