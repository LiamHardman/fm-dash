// Builds save_players.csv, the chat eval Dataset, with the browser save exporter itself
// (src/utils/fmSave/exportCsv.js), so it has exactly the columns a real save import uploads.
// In-game date 2027-01-15; the managed club is Northbridge FC. Regenerate after an intended
// export change:
//
//   node src/api/testdata/chateval/build-fixture.mjs
//
// chatbot_save_test.go pins the facts the evals rely on (who is injured, whose contract is
// expiring, who is club-trained), so a change here that breaks one fails loudly.

import { writeFileSync } from 'node:fs'
import { playersToCsv } from '../../../utils/fmSave/exportCsv.js'
import { ATTRIBUTE_KEYS, POSITION_NAMES } from '../../../utils/fmSave/layout.js'
import { statLine } from '../../../utils/fmSave/seasonStats.js'

const GAME_DATE = '2027-01-15'
const NATION = {
  England: 765,
  Spain: 796,
  Portugal: 788,
  Ireland: 789,
  Nigeria: 38,
  Jamaica: 377,
}

const days = (end) => (Date.parse(end) - Date.parse(GAME_DATE)) / 86_400_000
const ageOn = (birth) => {
  const [y, m, d] = birth.split('-').map(Number)
  const [gy, gm, gd] = GAME_DATE.split('-').map(Number)
  return gy - y - (gm < m || (gm === m && gd < d) ? 1 : 0)
}

// Outfield and goalkeeper attribute profiles: a base level plus a few standout attributes.
function attributes(level, standout = {}, keeper = false) {
  const gk = new Set([
    'handling',
    'aerial_reach',
    'command_of_area',
    'communication',
    'kicking',
    'throwing',
    'one_on_ones',
    'reflexes',
    'rushing_out',
    'punching',
    'eccentricity',
  ])
  const values = {}
  ATTRIBUTE_KEYS.forEach((key, i) => {
    const jitter = (i * 7) % 3
    values[key] = gk.has(key) ? (keeper ? level + jitter : 2) : keeper ? 6 + jitter : level + jitter - 1
  })
  return { ...values, consistency: 12, dirtiness: 8, important_matches: 12, injury_proneness: 8, versatility: 10, ...standout }
}

const ratings = (best) =>
  Object.fromEntries(POSITION_NAMES.map((name) => [name, best[name] ?? 1]))

const personality = (overrides = {}) => ({
  adaptability: 12,
  ambition: 12,
  loyalty: 12,
  pressure: 12,
  professionalism: 12,
  sportsmanship: 12,
  temperament: 12,
  controversy: 8,
  ...overrides,
})

const stats = (minutes, goals, assists, ratingSum, rated) =>
  statLine({ minutes, starts: rated, rated, ratingSum, goals, assists, shots: goals * 4, shotsOnTarget: goals * 2 })

function player(p) {
  const nation = p.nation ?? 'England'
  return {
    uniqueId: p.uid,
    name: p.name,
    nationDatabaseId: NATION[nation],
    nationName: nation,
    clubName: p.club,
    leagueName: p.league,
    clubNationName: p.basedIn,
    birthDate: p.birth,
    age: ageOn(p.birth),
    transferValue: p.value,
    wage: p.wage,
    leftFoot: 10,
    rightFoot: 18,
    positions: ratings(p.positions),
    attributes: p.attributes,
    personality: personality(p.personality),
    gender: 0,
    ca: p.ca,
    pa: p.pa,
    injured: p.injured ?? false,
    listingFlags: p.loanListed ? 0b10 : 0,
    contractEnd: p.contractEnd,
    contractDays: p.contractEnd ? days(p.contractEnd) : undefined,
    condition: p.condition ?? 97,
    sharpness: p.sharpness ?? 88,
    teamSlot: p.club ? (p.teamSlot ?? 1) : undefined,
    clubJoinDate: p.joined,
    secondNations: (p.secondNations ?? []).map((name) => ({ name, databaseId: NATION[name] })),
    seasonStats: p.stats ?? null,
  }
}

const northbridge = { club: 'Northbridge FC', league: 'Premier Division', basedIn: 'England' }
const harbour = { club: 'Harbour City', league: 'Premier Division', basedIn: 'England' }
const valle = { club: 'Real Valle', league: 'Liga Sur', basedIn: 'Spain' }

const players = [
  // --- Northbridge FC (the managed club) ---
  { ...northbridge, uid: 1001, name: 'Tom Archer', birth: '1999-09-12', positions: { STC: 20 }, attributes: attributes(15, { finishing: 18, off_the_ball: 17 }), ca: 140, pa: 148, value: 22_000_000, wage: 60_000, contractEnd: '2029-06-30', joined: '2023-07-01', stats: stats(1620, 11, 3, 1360, 18) },
  { ...northbridge, uid: 1002, name: 'Leo Marsh', birth: '1995-04-02', positions: { DC: 20 }, attributes: attributes(14, { marking: 17, tackling: 16, heading: 17 }), ca: 132, pa: 134, value: 6_000_000, wage: 45_000, contractEnd: '2027-06-30', joined: '2020-08-01', condition: 91, sharpness: 85, stats: stats(1710, 1, 0, 1330, 19) },
  { ...northbridge, uid: 1003, name: 'Dan Okafor', birth: '2002-11-20', secondNations: ['Nigeria'], positions: { MC: 20, DM: 16 }, attributes: attributes(14, { passing: 17, vision: 16 }), ca: 135, pa: 150, value: 18_000_000, wage: 40_000, contractEnd: '2030-06-30', joined: '2024-01-15', injured: true, condition: 70, sharpness: 40, stats: stats(810, 2, 4, 640, 9) },
  { ...northbridge, uid: 1004, name: 'Sam Reid', birth: '1997-06-30', positions: { GK: 20 }, attributes: attributes(15, { reflexes: 17, one_on_ones: 16 }, true), ca: 130, pa: 132, value: 8_000_000, wage: 35_000, contractEnd: '2028-06-30', joined: '2022-07-01', condition: 99, sharpness: 95, stats: stats(1800, 0, 0, 1350, 20) },
  { ...northbridge, uid: 1005, name: 'Jamie Cole', birth: '2007-03-10', positions: { AMR: 20, MR: 17 }, attributes: attributes(11, { dribbling: 15, acceleration: 16, pace: 16 }), ca: 110, pa: 165, value: 4_500_000, wage: 4_000, contractEnd: '2029-06-30', joined: '2022-08-01', teamSlot: 2, loanListed: true, personality: { professionalism: 17, ambition: 16 } },
  { ...northbridge, uid: 1006, name: 'Ryan Hale', birth: '2004-08-05', secondNations: ['Spain'], positions: { DL: 20, WBL: 18 }, attributes: attributes(13, { crossing: 15, stamina: 16 }), ca: 122, pa: 135, value: 7_500_000, wage: 20_000, contractEnd: '2028-06-30', joined: '2026-07-01', condition: 83, sharpness: 65, stats: stats(900, 0, 2, 690, 10) },
  { ...northbridge, uid: 1007, name: 'Alfie Penn', birth: '2009-05-01', positions: { MC: 20, AMC: 16 }, attributes: attributes(9, { passing: 13, vision: 14, decisions: 12 }), ca: 85, pa: 170, value: 1_200_000, wage: 900, contractEnd: '2028-06-30', joined: '2025-07-01', teamSlot: 2, personality: { professionalism: 19 } },
  { ...northbridge, uid: 1008, name: 'Marco Silva', birth: '1993-10-14', nation: 'Portugal', positions: { DM: 20, MC: 17 }, attributes: attributes(14, { tackling: 16, positioning: 17 }), ca: 128, pa: 130, value: 2_000_000, wage: 38_000, contractEnd: '2027-06-30', joined: '2021-07-01', condition: 88, stats: stats(1440, 0, 1, 1060, 16) },
  // --- Harbour City ---
  { ...harbour, uid: 2001, name: 'Kai Brennan', birth: '2001-02-17', nation: 'Ireland', positions: { STC: 20 }, attributes: attributes(15, { finishing: 17, pace: 18 }), ca: 145, pa: 150, value: 15_000_000, wage: 55_000, contractEnd: '2027-05-31', joined: '2022-01-10', stats: stats(1530, 12, 2, 1290, 17) },
  { ...harbour, uid: 2002, name: 'Luis Ortega', birth: '1998-12-03', nation: 'Spain', positions: { DC: 20 }, attributes: attributes(15, { marking: 17, heading: 16, injury_proneness: 17 }), ca: 138, pa: 140, value: 12_000_000, wage: 50_000, contractEnd: '2027-06-30', joined: '2023-08-20', stats: stats(1260, 1, 0, 980, 14) },
  { ...harbour, uid: 2003, name: 'Noah Price', birth: '2006-06-21', secondNations: ['Jamaica'], positions: { AMC: 20, STC: 15 }, attributes: attributes(13, { technique: 16, flair: 17 }), ca: 120, pa: 175, value: 20_000_000, wage: 15_000, contractEnd: '2030-06-30', joined: '2022-07-01', stats: stats(720, 4, 3, 580, 8) },
  // --- Real Valle ---
  { ...valle, uid: 3001, name: 'Pablo Ruiz', birth: '1996-07-19', nation: 'Spain', positions: { STC: 20 }, attributes: attributes(16, { finishing: 18, composure: 17 }), ca: 150, pa: 152, value: 25_000_000, wage: 80_000, contractEnd: '2027-06-30', joined: '2019-07-01', stats: stats(1700, 15, 4, 1430, 19) },
  { ...valle, uid: 3002, name: 'Iker Sanz', birth: '2000-09-09', nation: 'Spain', secondNations: ['England'], positions: { MC: 20 }, attributes: attributes(15, { passing: 17, teamwork: 18 }), ca: 141, pa: 146, value: 19_000_000, wage: 48_000, contractEnd: '2029-06-30', joined: '2021-01-30', personality: { professionalism: 20 }, stats: stats(1600, 3, 6, 1250, 18) },
  { ...valle, uid: 3003, name: 'Hugo Lema', birth: '1992-03-28', nation: 'Spain', positions: { GK: 20 }, attributes: attributes(14, { reflexes: 16 }, true), ca: 126, pa: 126, value: 900_000, wage: 22_000, contractEnd: '2027-03-31', joined: '2018-07-01', stats: stats(1620, 0, 0, 1210, 18) },
  // --- Free agent ---
  { uid: 4001, name: 'Ben Toye', birth: '1997-11-11', positions: { DC: 20 }, attributes: attributes(12, { marking: 15 }), ca: 112, pa: 115, value: 600_000, wage: undefined },
].map(player)

const out = new URL('./save_players.csv', import.meta.url)
writeFileSync(out, playersToCsv(players).csv)
console.log(`wrote ${players.length} players to ${out.pathname}`)
