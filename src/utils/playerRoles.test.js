import { describe, expect, it } from 'vitest'
import {
  hasPhaseRoles,
  outOfPossessionRolesOf,
  parseRole,
  roleLabel,
  roleScore,
  rolesOf,
} from './playerRoles'
import { getBestPlaystyle } from './playstyle'
import { FM27_PLAYSTYLES, PLAYSTYLE_TAGLINES } from './playstyleTaglines'

const WITH = 'DC - Centre-Back - In Possession'
const WITHOUT = 'DC - Centre-Back - Out of Possession'
const fm27 = {
  roleSpecificOveralls: [{ roleName: WITH, score: 70 }],
  outOfPossessionRoles: [
    { roleName: 'DC - Stopping Centre-Back - Out of Possession', score: 60 },
    { roleName: WITHOUT, score: 75 },
  ],
}
const fm24 = { roleSpecificOveralls: [{ roleName: 'DC - Central Defender - Defend', score: 70 }] }

describe('playerRoles', () => {
  it('reads the phase of an FM27 role where a duty would be', () => {
    expect(parseRole(WITH)).toEqual({
      position: 'DC',
      name: 'Centre-Back',
      duty: 'In Possession',
    })
    expect(hasPhaseRoles(fm27)).toBe(true)
    expect(hasPhaseRoles(fm24)).toBe(false)
    expect(hasPhaseRoles(null)).toBe(false)
    expect(roleLabel(WITH)).toBe('DC - Centre-Back')
    expect(roleLabel('DC - Central Defender - Defend')).toBe('DC - Central Defender - Defend')
    expect(roleLabel(undefined)).toBe('')
  })

  it('keeps the roles without the ball apart', () => {
    expect(rolesOf(fm27).map(({ roleName }) => roleName)).toEqual([WITH])
    expect(outOfPossessionRolesOf(fm27)[0].roleName).toBe(WITHOUT)
    expect(outOfPossessionRolesOf(fm24)).toEqual([])
    expect(roleScore(fm27, WITH)).toBe(70)
    expect(roleScore(fm27, WITHOUT)).toBe(75)
    expect(roleScore(fm24, WITHOUT)).toBeNull()
  })

  it('names playstyles after the roles of the game', () => {
    const attributes = {
      Fin: 1,
      Fir: 1,
      Ant: 1,
      Pac: 1,
      Cmp: 1,
      Str: 1,
      Fla: 20,
      Vis: 18,
      Pas: 15,
      Tec: 18,
      OtB: 20,
    }
    const player = (roleName) => ({
      shortPositions: ['AMC'],
      numericAttributes: attributes,
      roleSpecificOveralls: [{ roleName, score: 80 }],
    })
    expect(getBestPlaystyle(player('AMC - Trequartista - Attack')).playstyle).toBe('Trequartista')
    expect(getBestPlaystyle(player('AMC - Free Role - In Possession')).playstyle).toBe('Free Role')
    const known = Object.values(PLAYSTYLE_TAGLINES)
      .flat()
      .map(({ playstyle }) => playstyle)
    for (const name of Object.keys(FM27_PLAYSTYLES)) expect(known).toContain(name)
  })
})
