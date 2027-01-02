// End-to-end parsing of one FM27 save into player rows.
// Translated from fm27-scout-code (MIT, Copyright (c) 2026 FM27 Scout contributors),
// crates/fm27-core/src/parse.rs — the player path only (no finances, stadiums,
// injuries, suspensions or roles). See ./THIRD_PARTY.md.

import { readAttributeHistory } from './attributeHistory.js'
import { MISSING_U32, parseError, readI16, readU8, readU16, readU32 } from './bytes.js'
import { HISTORY_SECTION, readHistorySlot } from './careerHistory.js'
import { readClubReputations } from './clubStatus.js'
import { ClubIndex, clubByUniqueId, clubDisplayName } from './clubs.js'
import { SaveFile } from './container.js'
import { ContractDecoder } from './contracts.js'
import { readInjuredPindexes } from './injuries.js'
import { readLastContractEnd } from './lastContract.js'
import {
  ATTRIBUTE_KEYS,
  decodeDate,
  FEMALE,
  PlayerLayout as L,
  MALE,
  PERSONALITY_KEYS,
  PersonLayout,
  POSITION_NAMES,
  scaleAttribute,
  scalePercent,
  storedAttributeIndex,
} from './layout.js'
import { resolveClubLeagues } from './leagues.js'
import { decodeLeagueTables, readLeagueSections } from './leagueTables.js'
import { readMetadata } from './metadata.js'
import { NamePools } from './names.js'
import { NationIndex } from './nations.js'
import { PersonDecoder } from './persons.js'
import { closingPersonHeader, locatePlayerRecords } from './playerScan.js'
import {
  firstTeamLine,
  readSeasonLines,
  readSeasonStatsBody,
  SEASON_STATS_REGION,
} from './seasonStats.js'

const DEFAULT_CLOCK = '2026-07-01'

// Copied for each player and then filled in. Added one by one to an empty object, this many keys
// make V8 keep it as a hash table: 1 GB for 320,000 players, against 140 MB for these copies.
const BLANK_ATTRIBUTES = Object.fromEntries(ATTRIBUTE_KEYS.map((key) => [key, 0]))

/**
 * Parse a save from a container source (see container.js bufferSource/blobSource).
 * @param {{size:number, read(offset:number, length:number):Promise<Uint8Array>}} source
 * @param {(progress: {stage: string, current?: number, total?: number}) => void} [onProgress]
 * @param {{onSquad?: (players: object[], clubs: ClubIndex, metadata: object) => void,
 *   topPercent?: number}} [options]
 *   onSquad receives the managed club's players (without season stats) before the rest of
 *   the database is decoded; topPercent leaves out all but the best players. See parseGameDb.
 * @returns the players without their careers, which attachCareerHistory reads from `save`
 */
export async function parseSave(source, onProgress = () => {}, { onSquad, topPercent } = {}) {
  const started = performance.now()
  onProgress({ stage: 'opening' })
  const save = await SaveFile.open(source)
  try {
    return await parseOpenSave(save, started, onProgress, { onSquad, topPercent })
  } catch (error) {
    // A save that was overwritten meanwhile fails in any number of ways: say why instead.
    await save.assertUnchanged()
    throw error
  }
}

/**
 * Copy what is read after the squad is sent ahead (season statistics and careers), since the
 * user may go back to the game and save from then on.
 */
async function holdLateReads(save) {
  const ranges = []
  const section = save.sections.get(HISTORY_SECTION)
  if (section) ranges.push([section.frameOffset, section.frameOffset + section.compressedSize])
  if (save.directory.topEntries.some((entry) => entry.name === SEASON_STATS_REGION)) {
    ranges.push(save.regionAfter(SEASON_STATS_REGION))
  }
  await save.hold(ranges)
}

async function parseOpenSave(save, started, onProgress, { onSquad, topPercent }) {
  const metadata = await readMetadata(save)
  onProgress({ stage: 'decompressing' })
  let gameDb = await save.readSection('game_db')
  const clock = metadata.gameDate ?? DEFAULT_CLOCK
  // Injuries are read before game_db is decoded so the squad sent ahead already has them.
  onProgress({ stage: 'injuries' })
  const injuryWarnings = []
  const injured = await readInjuries(save, clock, injuryWarnings)
  const markInjuries = (players) => {
    if (injured) for (const player of players) player.injured = injured.has(player.pindex)
  }
  onProgress({ stage: 'tables' })
  const tableWarnings = []
  const leagueSections = await attemptLeagueSections(save, tableWarnings)
  await holdLateReads(save)
  await save.assertUnchanged()
  const result = parseGameDb(
    gameDb,
    clock,
    onProgress,
    metadata.managedClubUniqueId,
    onSquad &&
      ((squad, clubs) => {
        markInjuries(squad)
        onSquad(squad, clubs, { ...metadata, saveName: save.saveName })
      }),
    topPercent,
    leagueSections
  )
  markInjuries(result.players)
  result.report.warnings.push(...injuryWarnings, ...tableWarnings)
  // Drop game_db (~227 MB) before the stats frame (~73 MB) is decompressed.
  gameDb = undefined
  onProgress({ stage: 'stats' })
  Object.assign(
    result.report,
    await attachSeasonStats(save, result.players, result.clubs, result.report.warnings, onProgress)
  )
  return {
    save,
    metadata: { ...metadata, saveName: save.saveName },
    ...result,
    report: { ...result.report, elapsedMs: Math.round(performance.now() - started) },
  }
}

/**
 * Mark players injured on the game date (`player.injured`). A missing or unreadable
 * injury_manager adds a warning and leaves every player uninjured.
 */
export async function attachInjuries(save, players, clock, warnings) {
  const injured = await readInjuries(save, clock, warnings)
  if (injured) for (const player of players) player.injured = injured.has(player.pindex)
}

/** What the league tables are decoded from, or undefined (and a warning) when unreadable. */
async function attemptLeagueSections(save, warnings) {
  try {
    return await readLeagueSections(save)
  } catch (error) {
    warnings.push(`league tables unavailable: ${error.message}`)
    return undefined
  }
}

/** The pindexes injured on the game date, or undefined (and a warning) when unreadable. */
async function readInjuries(save, clock, warnings) {
  try {
    return readInjuredPindexes(await save.readSection('injury_manager'), clock)
  } catch (error) {
    warnings.push(`injuries unavailable: ${error.message}`)
    return undefined
  }
}

/**
 * Join each player's current-season Overall line. Afterwards `player.seasonStats` is the
 * summed line, or null when the player has no Overall line (all zeros); `seasonStints` and
 * `internationalStats` are for the career history (see readSeasonLines), and `firstTeamStats` is
 * the line without reserve and youth teams, for who played for one (see firstTeamLine). When the stats
 * can't be read it stays undefined (blank cells), a warning is added, and the import goes on.
 */
export async function attachSeasonStats(save, players, clubs, warnings, onProgress = () => {}) {
  const started = performance.now()
  let statsFrameBytes = 0
  let withStats = 0
  try {
    let body = await readSeasonStatsBody(save)
    statsFrameBytes = body.length
    onProgress({ stage: 'stats', current: 1, total: 2 })
    const lines = readSeasonLines(body)
    body = undefined
    for (const player of players) {
      const { overall, stints, international } = lines.get(player.pindex + 1) ?? {}
      player.seasonStats = overall ?? null
      player.seasonStints = stints
      player.internationalStats = international
      player.firstTeamStats = firstTeamLine(stints, (teamId) =>
        teamId === undefined ? player.teamSlot - 1 : clubs?.teamFields(teamId)?.slot
      )
      if (overall) withStats++
    }
  } catch (error) {
    for (const player of players) player.seasonStats = undefined
    warnings.push(`season stats unavailable: ${error.message}`)
  }
  return { withStats, statsMs: Math.round(performance.now() - started), statsFrameBytes }
}

/**
 * Decode every player in a decompressed game_db.
 * Club, league and contract joins are best-effort: when one cannot be read, players
 * still decode with those columns blank and the report says so.
 *
 * With a managed club of known gender, players of the other gender are dropped before they
 * are decoded (`report.excludedByGender`). Players of unknown gender are kept, and so is
 * everyone when the managed club is unknown.
 *
 * With onSquad and a managed club in the club table, the club's players are decoded first and
 * handed to onSquad(squad, clubs) before everyone else is, so a caller can show the user's
 * own team while the rest decodes. They are decoded again, unchanged, in the full pass.
 *
 * With a topPercent under 100, only that share of the players is decoded: those of highest
 * potential ability, and the managed club's whatever theirs is, on loan or not. The app hides
 * potential unless asked to show it, so it calls them the best players and no more.
 *
 * With leagueSections (readLeagueSections), the active leagues' tables are decoded too, and give
 * a Division to clubs that have played no league match yet.
 */
export function parseGameDb(
  gameDb,
  clock,
  onProgress = () => {},
  managedClubUniqueId = undefined,
  onSquad = undefined,
  topPercent = 100,
  leagueSections = undefined
) {
  const warnings = []
  onProgress({ stage: 'names' })
  const names = NamePools.locate(gameDb)
  let nations
  try {
    nations = NationIndex.read(gameDb)
  } catch {
    nations = new NationIndex()
  }
  onProgress({ stage: 'scanning' })
  const index = locatePlayerRecords(gameDb, names.endOffset)
  onProgress({ stage: 'clubs' })
  let clubs
  try {
    clubs = ClubIndex.read(gameDb)
    for (const club of clubs.clubs) club.nationName = nations.nameFor(club.nationId)
  } catch (error) {
    clubs = undefined
    warnings.push(`club table unavailable: ${error.message}`)
  }
  if (clubs) {
    const reputations = readClubReputations(gameDb, clubs.uidByIndex)
    for (const club of clubs.clubs) club.reputation = reputations.get(club.uid)
    if (reputations.size === 0) warnings.push('club reputations unavailable')
  }
  let leagueTables = []
  let leagueByClub
  if (clubs && leagueSections) {
    try {
      const decoded = decodeLeagueTables(leagueSections, clubs, nations, warnings)
      leagueTables = decoded.leagues
      leagueByClub = decoded.leagueByClub
    } catch (error) {
      warnings.push(`league tables unavailable: ${error.message}`)
    }
  }
  let division = { divisionClubs: 0, divisionMs: 0 }
  if (clubs) {
    try {
      const { divisionClubs, divisionMs } = resolveClubLeagues(
        gameDb,
        clubs,
        nations,
        clock,
        leagueByClub
      )
      division = { divisionClubs, divisionMs }
    } catch (error) {
      warnings.push(`club leagues unavailable: ${error.message}`)
    }
  }
  const managedClub = clubByUniqueId(clubs, managedClubUniqueId)
  const managedClubUid = managedClub?.uid
  const clubGender = managedClub?.gender
  const keepGender = clubGender === MALE || clubGender === FEMALE ? clubGender : undefined
  const contracts = new ContractDecoder(clubs, clock)
  const personDecoder = new PersonDecoder(names, clock)

  const total = index.records.length
  const teamIdAt = (offset) => {
    const raw = readU32(gameDb, offset + L.TEAM_ID_OFFSET) ?? MISSING_U32
    return raw === MISSING_U32 ? undefined : raw
  }

  // What a record needs to be decoded, and whether its player is of the other gender.
  const locateRecord = (position) => {
    const record = index.records[position]
    const offset = record.offset
    const windowEnd = index.windowEnd(position, gameDb.length)

    const teamId = teamIdAt(offset)
    const club = teamId === undefined ? undefined : clubs?.teamFields(teamId)
    const closing = closingPersonHeader(gameDb, record.pindex, offset + L.DECODE_EXTENT, windowEnd)
    const gender = personGender(gameDb, closing?.[0]) ?? club?.gender
    const excluded = keepGender !== undefined && gender !== undefined && gender !== keepGender
    return { position, record, offset, windowEnd, teamId, club, closing, gender, excluded }
  }
  const decodeContract = ({ position, record, offset, windowEnd, club }) =>
    contracts.decode(gameDb, offset, windowEnd, position + 1 === total, record.pindex, club?.uid)
  const isManagedClub = (uid) => managedClubUid !== undefined && uid === managedClubUid

  // One record: { excluded: true } for a player of the other gender, else the player and
  // whether its club and person were found.
  const decodeRecord = (position) => {
    const located = locateRecord(position)
    if (located.excluded) return { excluded: true }
    const { record, offset, windowEnd, teamId, club, closing, gender } = located
    const person = personDecoder.decode(gameDb, offset + 100, closing ? closing[0] : windowEnd)
    const contract = decodeContract(located)
    const parentClub = clubs?.clubByUid.get(contract?.loan?.parentClubUid)

    const attributeStart = offset + L.ATTRIBUTES_OFFSET
    const attributes = { ...BLANK_ATTRIBUTES }
    ATTRIBUTE_KEYS.forEach((key, i) => {
      attributes[key] = scaleAttribute(
        readU8(gameDb, attributeStart + storedAttributeIndex(i)) ?? 0
      )
    })
    const positions = {}
    POSITION_NAMES.forEach((name, i) => {
      positions[name] = readU8(gameDb, offset + L.RATINGS_OFFSET + i) ?? 1
    })

    const transferValueRaw = readU32(gameDb, offset + L.TRANSFER_VALUE_OFFSET) ?? MISSING_U32
    const transferValue =
      transferValueRaw === MISSING_U32 ||
      transferValueRaw === L.TRANSFER_VALUE_PLACEHOLDER ||
      transferValueRaw === 0
        ? undefined
        : transferValueRaw
    const rawPa = readI16(gameDb, offset + L.PA_OFFSET) ?? -1
    const managed = isManagedClub(club?.uid) || isManagedClub(parentClub?.uid)

    const player = {
      uid: record.uid,
      pindex: record.pindex, // internal: the season-stats key is pindex + 1; not exported
      uniqueId: closing?.[1],
      name: person?.name,
      firstName: person?.firstName,
      lastName: person?.lastName,
      commonName: person?.commonName,
      birthDate: person?.birthDate,
      age: person?.age,
      nationId: person?.nationId,
      nationName: person ? nations.nameFor(person.nationId) : undefined,
      nationDatabaseId: person ? nations.databaseIdFor(person.nationId) : undefined,
      secondNationIds: person?.secondNationIds ?? [],
      // The other nations by name and database id (the export prefers the FIFA code).
      secondNations: (person?.secondNationIds ?? []).map((id) => ({
        name: nations.nameFor(id),
        databaseId: nations.databaseIdFor(id),
      })),
      personality: person
        ? Object.fromEntries(PERSONALITY_KEYS.map((key, i) => [key, person.personality[i]]))
        : undefined,
      appearance: person?.appearance,
      traits: person?.traits,
      heightCm: readU8(gameDb, offset + L.HEIGHT_OFFSET) ?? 0,
      reputation: readU16(gameDb, offset + L.CURRENT_REPUTATION_OFFSET) ?? 0,
      homeReputation: readU16(gameDb, offset + L.HOME_REPUTATION_OFFSET) ?? 0,
      worldReputation: readU16(gameDb, offset + L.WORLD_REPUTATION_OFFSET) ?? 0,
      ca: readU16(gameDb, offset + L.CA_OFFSET) ?? 0,
      pa: rawPa < 0 ? undefined : rawPa,
      teamId,
      clubUid: club?.uid,
      clubName: clubDisplayName(club),
      clubLongName: club?.name,
      clubNationName: club?.nationName,
      clubReputation: club?.reputation,
      leagueName: club?.leagueName,
      // internal: the Division's competition database id (scripts/fm27-division-names.mjs)
      leagueDatabaseId: club?.leagueCompetition?.databaseId,
      gender,
      clubJoinDate: decodeDate(gameDb, offset + L.CLUB_JOIN_DATE_OFFSET),
      attributes,
      leftFoot: scaleAttribute(readU8(gameDb, attributeStart + L.LEFT_FOOT_INDEX) ?? 0),
      rightFoot: scaleAttribute(readU8(gameDb, attributeStart + L.RIGHT_FOOT_INDEX) ?? 0),
      positions,
      transferValue,
      wage: contract?.wage,
      ...contractTerm(contract?.end, clock),
      daysWithoutClub:
        club || !closing
          ? undefined
          : daysBetween(
              readLastContractEnd(gameDb, offset + L.DECODE_EXTENT, closing[0], clock),
              clock
            ),
      condition: scalePercent(readU16(gameDb, offset + L.CONDITION_OFFSET)),
      sharpness: scalePercent(readU16(gameDb, offset + L.MATCH_SHARPNESS_OFFSET)),
      // The player's team in the club's own list: 1 is the first team.
      teamSlot: club ? club.slot + 1 : undefined,
      // On loan: the club that holds the contract. clubName is where the player plays.
      parentClubName: clubDisplayName(parentClub),
      parentLeagueName: parentClub?.leagueName,
      loanEnd: parentClub && contract.loan.end,
      listingFlags: contract?.listingFlags,
      listingCode: contract?.listingCode,
      // internal: the player's career-history slot (careerHistory.js); not exported
      historySlot: closing
        ? readHistorySlot(gameDb, offset + L.DECODE_EXTENT, closing[0])
        : undefined,
      // internal: monthly attributes, which the game keeps for the user's own players only
      attributeHistory: managed
        ? readAttributeHistory(gameDb, offset, closing ? closing[0] : windowEnd)
        : undefined,
      managed, // internal: of the managed club, on loan or not
    }
    return { player, hasClub: Boolean(club), hasPerson: Boolean(person) }
  }

  if (onSquad && managedClub) {
    onProgress({ stage: 'squad' })
    const squad = []
    for (let position = 0; position < total; position++) {
      const teamId = teamIdAt(index.records[position].offset)
      if (teamId === undefined || clubs.teamFields(teamId)?.uid !== managedClubUid) continue
      const decoded = decodeRecord(position)
      if (decoded.player) squad.push(decoded.player)
    }
    if (squad.length > 0) onSquad(squad, clubs)
  }

  // The positions to decode for topPercent.
  const chooseBest = () => {
    onProgress({ stage: 'ranking' })
    const ranked = []
    const chosen = new Set()
    let excluded = 0
    for (let position = 0; position < total; position++) {
      const located = locateRecord(position)
      if (located.excluded) {
        excluded++
        continue
      }
      ranked.push({
        position,
        pa: readI16(gameDb, located.offset + L.PA_OFFSET) ?? -1,
        ca: readU16(gameDb, located.offset + L.CA_OFFSET) ?? 0,
      })
      if (
        isManagedClub(located.club?.uid) ||
        (managedClubUid !== undefined &&
          isManagedClub(decodeContract(located)?.loan?.parentClubUid))
      ) {
        chosen.add(position)
      }
    }
    ranked.sort((a, b) => b.pa - a.pa || b.ca - a.ca)
    const count = Math.ceil((ranked.length * topPercent) / 100)
    for (const { position } of ranked.slice(0, count)) chosen.add(position)
    return { chosen, excluded, eligible: ranked.length }
  }
  const best = topPercent < 100 ? chooseBest() : undefined

  const players = []
  let withPerson = 0
  let withClub = 0
  let excludedByGender = best?.excluded ?? 0
  for (let position = 0; position < total; position++) {
    if (position % 5000 === 0) onProgress({ stage: 'decoding', current: position, total })
    if (best && !best.chosen.has(position)) continue
    const decoded = decodeRecord(position)
    if (decoded.excluded) {
      excludedByGender++
      continue
    }
    if (decoded.hasClub) withClub++
    if (decoded.hasPerson) withPerson++
    players.push(decoded.player)
  }

  if (players.length === 0) throw parseError('no players decoded')
  onProgress({ stage: 'done', current: players.length, total: players.length })
  return {
    players,
    clubs, // the ClubIndex (undefined when unreadable), for the managed-club lookup
    leagueTables, // the active leagues' (decodeLeagueTables); none when unreadable
    report: {
      players: players.length,
      markerless: index.markerless,
      keptGender: keepGender,
      excludedByGender,
      // How many there were to choose from, when topPercent left some out.
      ...(best ? { topPercent, playersInSave: best.eligible } : {}),
      withPerson,
      withClub,
      withContract: players.filter((player) => player.wage !== undefined).length,
      withDivision: players.filter((player) => player.leagueName).length,
      withAttributeHistory: players.filter((player) => player.attributeHistory).length,
      ...division,
      warnings,
    },
  }
}

/** The contract's end date and the whole days left on it; empty for one already over. */
function contractTerm(end, clock) {
  if (!end || end < clock) return {}
  return { contractEnd: end, contractDays: daysBetween(clock, end) }
}

/** Whole days from one ISO date to another, or undefined without the first. */
const daysBetween = (from, to) => from && (Date.parse(to) - Date.parse(from)) / 86_400_000

/** MALE or FEMALE from the person flags, or undefined without a closing person header. */
function personGender(gameDb, closingOffset) {
  if (closingOffset === undefined) return undefined
  const flags = readU8(gameDb, closingOffset + PersonLayout.FLAGS_OFFSET_FROM_CLOSING)
  if (flags === undefined) return undefined
  return flags & PersonLayout.FEMALE_FLAG ? FEMALE : MALE
}
