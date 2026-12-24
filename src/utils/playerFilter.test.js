import { describe, expect, it } from 'vitest'
import { computed, ref } from 'vue'
import { EUCountries, getAllEuropeanCountries } from './countryMapping.js'
import { createOverallView, createPlayerFilter } from './playerFilter.js'

const striker = {
  uid: 1,
  name: 'Ann Other',
  club: 'Reds',
  position: 'AM (RL), ST (C)',
  shortPositions: ['AMR', 'AML', 'ST'],
  nationality: 'Wales',
  media_handling: 'Evasive, Reserved',
  age: 24,
  transfer_value: '£4.8M - £14.5M',
  transferValueAmount: 14500000,
  wageAmount: 20000,
  Overall: 80,
  attributes: { Fin: '15', 'L Th': '4' },
  roleSpecificOveralls: [{ roleName: 'ST - Poacher', score: 88 }],
}
const passes = (filters, player = striker, options) => createPlayerFilter(filters, options)(player)

describe('createPlayerFilter', () => {
  it.each([
    [{}, true],
    [{ name: 'ann' }, true],
    [{ name: 'bob' }, false],
    [{ club: 'Blues' }, false],
    [{ position: ['ST', 'GK'] }, true],
    [{ position: ['GK'] }, false],
    [{ role: 'ST - Poacher' }, true],
    [{ role: 'ST - Target' }, false],
    [{ nationality: ['England'] }, false],
    [{ continentNationalities: getAllEuropeanCountries() }, true],
    [{ continentNationalities: EUCountries }, false],
    [{ continentNationalities: getAllEuropeanCountries(), nationality: ['England'] }, false],
    [{ mediaHandling: ['Reserved'] }, true],
    [{ mediaHandling: ['Outspoken'] }, false],
    [{ ageRange: { min: 25, max: 30 } }, false],
    [{ ageRange: { min: 25, max: 0 } }, true],
    [{ transferValueRangeLocal: { min: 0, max: 1000000 } }, true],
    [{ transferValueRangeLocal: { min: 0, max: 1000000, userSet: true } }, false],
    [{ transferValueRangeLocal: { min: 1000000, max: 20000000, userSet: true } }, true],
    [{ maxSalary: 10000 }, false],
    [{ minOverall: 81 }, false],
    [{ minFin: 15, minLTh: 4 }, true],
    [{ minLTh: 5 }, false],
  ])('%j -> %s', (filters, expected) => {
    expect(passes(filters)).toBe(expected)
  })

  it.each([
    ['', true],
    [undefined, true],
    ['Free Agent', true],
    ['Freedom FC', false],
  ])('treats a club of %j as a free agent: %s', (club, expected) => {
    expect(passes({ freeAgentsOnly: true }, { ...striker, club })).toBe(expected)
  })

  it('excludes players that are not for sale once a transfer range is set', () => {
    const filters = { transferValueRangeLocal: { min: 0, max: 20000000, userSet: true } }
    expect(passes(filters, { ...striker, transfer_value: 'Not for Sale' })).toBe(false)
  })

  it.each(['€4.8M - €14.5M', '$14.5M', 'R$14.5M'])('applies the transfer range to %s', (text) => {
    const player = { ...striker, transfer_value: text }
    const range = (min, max) => ({ transferValueRangeLocal: { min, max, userSet: true } })
    expect(passes(range(10000000, 20000000), player)).toBe(true)
    expect(passes(range(15000000, 0), player)).toBe(false)
    expect(passes(range(0, 14000000), player)).toBe(false)
  })

  it('applies Inf and hidden-attribute filters only where the Dataset supports them', () => {
    const injured = { ...striker, inf: 'Inj', hiddenAttributes: { Consistency: 5 } }
    const filters = { hideInjured: true }
    expect(passes(filters, injured)).toBe(true)
    expect(passes(filters, injured, { infAvailable: true })).toBe(false)
    const hidden = { minHiddenConsistency: 10 }
    expect(passes(hidden, injured)).toBe(true)
    expect(passes(hidden, injured, { hiddenAttributesAvailable: true })).toBe(false)
  })

  it('applies minimum CA, and minimum PA only where the Dataset has it', () => {
    const able = { ...striker, ca: 120, pa: 150 }
    const paAvailable = { paAvailable: true }
    expect(passes({ minCA: 120, minPA: 150 }, able, paAvailable)).toBe(true)
    expect(passes({ minCA: 121 }, able)).toBe(false)
    expect(passes({ minPA: 151 }, able, paAvailable)).toBe(false)
    expect(passes({ minPA: 1 }, striker, paAvailable)).toBe(false)
    expect(passes({ minPA: 151 }, striker)).toBe(true)
  })

  it('recomputes when a reactive filter is changed in place', () => {
    const filters = ref({ name: '', transferValueRangeLocal: { min: 0, max: 1, userSet: false } })
    const matches = computed(() => [striker].filter(createPlayerFilter(filters.value)).length)
    expect(matches.value).toBe(1)
    filters.value.transferValueRangeLocal.userSet = true
    expect(matches.value).toBe(0)
  })
})

describe('createOverallView', () => {
  it('returns the same players untouched when neither a role nor the stat summary is used', () => {
    const players = [striker]
    expect(createOverallView()(players)).toBe(players)
  })

  it('keeps a player identical across filter changes, until the role changes', () => {
    const view = createOverallView()
    const role = 'ST - Poacher'
    const [first] = view([striker], { role })
    expect(first.Overall).toBe(88)
    expect(view([{ ...striker, uid: 2 }, striker], { role })[1]).toBe(first)
    expect(view([striker], { role: 'ST - Target' })[0]).toBe(striker)
    expect(striker.Overall).toBe(80)
  })
})
