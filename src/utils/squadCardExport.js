import { zipSync } from 'fflate'

export const SQUAD_VIEW_LABELS = {
  all: 'All',
  firstTeam: 'First Team',
  others: 'Youth & Reserves',
  loanedOut: 'Out on Loan',
}

/**
 * The in-game year the squad was read in: any player's contract end minus its days
 * remaining, both from the same save (mirrors datasetGameDate in the API). Null if unknown.
 */
export function inferGameYear(players) {
  for (const player of players ?? []) {
    if (!player?.contractEnd || !(player.contractDays > 0)) continue
    const end = new Date(`${player.contractEnd}T00:00:00Z`)
    if (Number.isNaN(end.getTime())) continue
    end.setUTCDate(end.getUTCDate() - player.contractDays)
    return end.getUTCFullYear()
  }
  return null
}

// Characters Windows, macOS or Linux refuse in a file name.
const unsafeFileName = (name) =>
  String(name ?? '')
    .replace(/[\\/:*?"<>|]+/g, '_')
    .replace(/\p{Cc}+/gu, '')
    .replace(/\s+/g, ' ')
    .trim()

/** "[TeamName] [GameYear] [View].zip", dropping the year when it is not known. */
export function squadZipName(teamName, gameYear, view) {
  const parts = [unsafeFileName(teamName) || 'Squad', gameYear, SQUAD_VIEW_LABELS[view] ?? 'All']
  return `${parts.filter(Boolean).join(' ')}.zip`
}

/** A card's file name, without extension: "Bukayo Saka (23)", or just the name if age is unknown. */
export function cardFileName(player) {
  const name = String(player?.name ?? '').trim() || 'Player'
  const age = Number.parseInt(player?.age, 10)
  return Number.isFinite(age) && age > 0 ? `${name} (${age})` : name
}

/** Zips [{ name, data: Uint8Array, extension }] (repeated names numbered); returns the ZIP bytes. */
export function zipCardImages(files) {
  const used = new Map()
  const entries = {}
  for (const { name, data, extension } of files) {
    const base = unsafeFileName(name) || 'Player'
    const count = (used.get(base.toLowerCase()) ?? 0) + 1
    used.set(base.toLowerCase(), count)
    // The images are already compressed: storing them is as small and far quicker.
    entries[`${count > 1 ? `${base} (${count})` : base}.${extension}`] = [data, { level: 0 }]
  }
  return zipSync(entries)
}
