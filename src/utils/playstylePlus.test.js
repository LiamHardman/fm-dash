import { describe, expect, it } from 'vitest'
import { renderPlayerCard } from '../cards/forged-crest.mjs'
import { PLAYSTYLE_PLUS_CATALOG } from '../cards/playstyle-plus-catalog.mjs'
import { mapPlayerCard } from './playerCardMapper'
import { PLAYSTYLE_PLUS_RULES, rankPlaystylePlus } from './playstylePlus'
import { PLAYSTYLE_PLUS_BASELINES } from './playstylePlusBaselines'

const mapped = (numericAttributes, position = 'ST (C)', { overall, ...options } = {}) =>
  mapPlayerCard({ numericAttributes, position, overall }, options)
const badge = (...args) => mapped(...args).playstylePlus
const all = (value, keys) => Object.fromEntries(keys.split(' ').map((key) => [key, value]))

describe('FM Playstyle+ selection', () => {
  it('has a baseline for every badge in every position group that can have it, and no other', () => {
    const expected = {}
    for (const { id, core, possible } of PLAYSTYLE_PLUS_RULES) {
      expect(PLAYSTYLE_PLUS_CATALOG).toHaveProperty(id)
      for (const group of [...core, ...possible]) {
        expected[group] ??= []
        expected[group].push(id)
      }
    }
    const actual = Object.entries(PLAYSTYLE_PLUS_BASELINES).map(([group, badges]) => [
      group,
      Object.keys(badges).sort(),
    ])
    expect(Object.fromEntries(actual)).toEqual(
      Object.fromEntries(Object.entries(expected).map(([group, ids]) => [group, ids.sort()]))
    )
    expect(new Set(PLAYSTYLE_PLUS_RULES.map(({ id }) => id))).toEqual(
      new Set(Object.keys(PLAYSTYLE_PLUS_CATALOG))
    )
  })

  it.each(PLAYSTYLE_PLUS_RULES.map((rule) => [rule.id, [...rule.core, ...rule.possible][0], rule]))(
    'lets a player with 20s behind it have %s (%s)',
    (id, group, rule) => {
      const position = { FB: 'RB', DM: 'CDM', AM: 'CAM', W: 'LW' }[group] || group
      const attributes = Object.fromEntries(rule.weights.map(([key]) => [key, 20]))
      const ranked = (value) => rankPlaystylePlus({ attributes: value }, position).map((r) => r.id)
      expect(ranked(attributes)).toContain(id)
      // One poor attribute rules the badge out, however good the others are.
      expect(ranked({ ...attributes, [rule.weights.at(-1)[0]]: 13 })).not.toContain(id)
    }
  )

  it('picks what the player stands out in, not the badge with the most attributes', () => {
    // A winger with 20 Pace who also met the old four-attribute Press Proven rule.
    const winger = {
      Dri: 16,
      Agi: 16,
      Pas: 16,
      Bal: 16,
      Cmp: 14,
      Fir: 15,
      Tec: 15,
      Pac: 20,
      Acc: 19,
    }
    expect(badge(winger, 'AM (L)')).toBe('rapid')
  })

  it('compares players with those of their own position', () => {
    const attributes = all(16, 'Tck Ant Pos Dec Pas Vis')
    // Ordinary passing for a midfielder is rare in a centre-back.
    expect(badge(attributes, 'D (C)')).toBe('long-ball-pass')
    expect(badge(attributes, 'M (C)')).toBe('anticipate')
  })

  it('keeps badges to the positions they suit', () => {
    const passer = all(18, 'Pas Fir Dec Tea OtB Cmp')
    expect(badge(passer, 'M (C)')).toBe('tiki-taka')
    expect(badge(passer, 'ST (C)')).not.toBe('tiki-taka')
    expect(badge({ Str: 19, Bal: 18 }, 'ST (C)')).toBe('enforcer')
    expect(badge({ Str: 19, Bal: 18 }, 'AM (C)')).toBeUndefined()
    expect(badge({ Pac: 20, Acc: 20, Dri: 20 }, 'GK')).toBeUndefined()
  })

  it('judges goalkeepers by skill, not by tendencies alone', () => {
    expect(badge({ Pun: 20 }, 'GK')).toBeUndefined()
    expect(badge(all(17, 'Aer Cmd Han'), 'GK')).toBe('cross-claimer')
  })

  it('asks more for some badges than for others', () => {
    expect(badge({ Wor: 17, Sta: 16 }, 'M (C)')).toBe('relentless')
    expect(badge({ Wor: 16, Sta: 16 }, 'M (C)')).toBeUndefined()
    expect(badge({ Fre: 18 }, 'M (C)')).toBe('dead-ball')
    expect(badge({ Fre: 17 }, 'M (C)')).toBeUndefined()
    expect(badge({ Pac: 17, Acc: 16, Dri: 16 }, 'AM (L)')).toBe('rapid')
    expect(badge({ Pac: 16, Acc: 18, Dri: 17 }, 'AM (L)')).toBeUndefined()
    expect(badge({ Pac: 17, Acc: 16, Dri: 15 }, 'AM (L)')).toBeUndefined()
    expect(badge({ Acc: 18, Agi: 15 }, 'AM (L)')).toBe('quick-step')
    expect(badge({ Acc: 17, Agi: 16 }, 'AM (L)')).toBeUndefined()
    expect(badge({ Acc: 16, Agi: 20 }, 'AM (L)')).toBeUndefined()
  })

  it('gives Long Throw only to those who qualify for nothing else', () => {
    expect(badge({ 'L Th': 20 }, 'D (R)')).toBe('long-throw')
    expect(badge({ 'L Th': 20, Cro: 17 }, 'D (R)')).toBe('whipped-pass')
  })

  it('gives no badge below an Overall of 65, but allows an unknown one', () => {
    expect(badge({ Fre: 20 }, 'M (C)', { overall: 64 })).toBeUndefined()
    expect(badge({ Fre: 20 }, 'M (C)', { overall: 65 })).toBe('dead-ball')
    expect(badge({ Fre: 20 }, 'M (C)')).toBe('dead-ball')
  })

  it('goes by the best position, whatever role or position the card shows', () => {
    const player = {
      numericAttributes: { Str: 19, Bal: 18 },
      position: 'M (C), ST (C)',
      roleSpecificOveralls: { 'ST - Target Forward': 80, 'MC - Central Midfielder': 60 },
    }
    expect(mapPlayerCard(player).playstylePlus).toBe('enforcer')
    const shown = mapPlayerCard(player, { selectedRole: 'MC - Central Midfielder' })
    expect(shown.primaryPosition).toBe('CM')
    expect(shown.playstylePlus).toBe('enforcer')
    expect(mapPlayerCard(player, { positionOverride: 'MC' }).playstylePlus).toBe('enforcer')
  })

  it('uses real FM maps, rejects missing or invalid attributes, and never reads summary stats', () => {
    const position = 'M (C)'
    expect(mapPlayerCard({ position, attributes: { Fre: '20' } }).playstylePlus).toBe('dead-ball')
    expect(mapPlayerCard({ position, numeric_attributes: { Fre: 20 } }).playstylePlus).toBe(
      'dead-ball'
    )
    expect(
      mapPlayerCard({ position, attributes: { Fre: 20 }, numericAttributes: {} }).playstylePlus
    ).toBe('dead-ball')
    expect(mapPlayerCard({ position, pac: 18, dri: 18 }).playstylePlus).toBeUndefined()
    expect(mapPlayerCard({ attributes: { Fre: 20 } }).playstylePlus).toBeUndefined()
    for (const Fre of [undefined, null, '', ' ', '-', '17-20', true, 0, 21, NaN, Infinity]) {
      expect(badge({ Fre }, position)).toBeUndefined()
    }
  })

  it('honours explicit assignments and None ahead of automatic eligibility', () => {
    const player = {
      position: 'M (C)',
      numericAttributes: { Fre: 20 },
      playstyle_plus: 'technical',
    }
    expect(mapPlayerCard(player).playstylePlus).toBe('technical')
    expect(mapPlayerCard(player, { playstylePlus: 'rapid' }).playstylePlus).toBe('rapid')
    expect(mapPlayerCard(player, { playstylePlus: '' }).playstylePlus).toBeUndefined()
  })

  it('renders the selected badge with the specified Playstyle+ spelling and keeper label', () => {
    const svg = renderPlayerCard({ player: mapped({ TRO: 18, '1v1': 20 }, 'GK') })
    expect(svg).toContain('data-playstyle-plus="rush-out"')
    expect(svg).toContain('1v1 Close Down Playstyle+')
    expect(svg).not.toContain('PlayStyle+')
  })
})
