import { describe, expect, it } from 'vitest'
import {
  averageRating,
  seasonClub,
  seasonLabel,
  seasonRows,
  summariseCareer,
} from './careerHistory.js'

const season = (overrides) => ({
  year: 2046,
  current: false,
  international: false,
  club: 'Levski Karlovo',
  teamSlot: 1,
  apps: 0,
  subs: 0,
  goals: 0,
  assists: 0,
  minutes: 0,
  ratingSum: 0,
  rated: 0,
  ...overrides,
})

const career = [
  season({
    year: 2044,
    club: 'Levski Karlovo',
    apps: 10,
    subs: 4,
    goals: 2,
    minutes: 1000,
    ratingSum: 910,
    rated: 14,
  }),
  season({
    year: 2045,
    club: 'Levski Karlovo',
    apps: 30,
    goals: 12,
    assists: 6,
    minutes: 2700,
    ratingSum: 2160,
    rated: 30,
  }),
  season({
    year: 2045,
    international: true,
    club: '',
    teamSlot: 0,
    apps: 3,
    goals: 1,
    minutes: 270,
    ratingSum: 210,
    rated: 3,
  }),
  season({
    year: 0,
    current: true,
    club: 'CSKA 1948',
    apps: 14,
    goals: 5,
    minutes: 1260,
    ratingSum: 1000,
    rated: 14,
  }),
  season({
    year: 2046,
    club: 'CSKA 1948',
    teamSlot: 2,
    apps: 2,
    minutes: 180,
    ratingSum: 140,
    rated: 2,
  }),
]

describe('career history display helpers', () => {
  it('labels seasons by their start year', () => {
    expect(seasonLabel(season({ year: 2047 }))).toBe('2047/48')
    expect(seasonLabel(season({ year: 2099 }))).toBe('2099/00')
    expect(seasonLabel(season({ year: 0, current: true }))).toBe('Current')
  })

  it('names reserve sides, internationals and spells without a club', () => {
    expect(seasonClub(season({ teamSlot: 2 }))).toBe('Levski Karlovo (2nd team)')
    expect(seasonClub(season({ teamSlot: 3 }))).toBe('Levski Karlovo (3rd team)')
    expect(seasonClub(season({ international: true, club: '' }))).toBe('International')
    expect(seasonClub(season({ club: '' }))).toBe('Without club')
  })

  it('weights the average rating by rated games', () => {
    expect(averageRating({ ratingSum: 2160, rated: 30 })).toBe(7.2)
    expect(averageRating({ ratingSum: 0, rated: 0 })).toBeNull()
  })

  it('leaves internationals out of the totals and lists clubs in joining order', () => {
    const summary = summariseCareer(career)
    expect(summary.club).toMatchObject({
      apps: 56,
      subs: 4,
      appearances: 60,
      goals: 19,
      assists: 6,
    })
    expect(summary.club.averageRating).toBe(averageRating({ ratingSum: 4210, rated: 60 }))
    expect(summary.clubs).toEqual([
      { club: 'Levski Karlovo', span: '2044–2046', appearances: 44, goals: 14 },
      { club: 'CSKA 1948', span: '2046–now', appearances: 16, goals: 5 },
    ])
  })

  it('lists seasons newest first with the current season on top', () => {
    expect(seasonRows(career).map((row) => [row.label, row.clubLabel, row.appearances])).toEqual([
      ['Current', 'CSKA 1948', 14],
      ['2046/47', 'CSKA 1948 (2nd team)', 2],
      ['2045/46', 'Levski Karlovo', 30],
      ['2045/46', 'International', 3],
      ['2044/45', 'Levski Karlovo', 14],
    ])
  })
})
