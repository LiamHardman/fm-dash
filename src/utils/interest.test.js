import { describe, expect, it } from 'vitest'
import { INTEREST_CHOICES, interestRank, interestText } from './interest'
import { sortPlayers } from './playerSorting'

describe('interest in joining', () => {
  it('names the levels, and nothing it does not know', () => {
    expect(interestText('likely')).toBe('Likely')
    expect(interestText(undefined)).toBe('')
    expect(interestRank('likely')).toBeGreaterThan(interestRank('unlikely'))
    expect(interestRank('')).toBeNull()
  })

  it('offers no choice that would leave out nobody', () => {
    expect(INTEREST_CHOICES.map(({ label }) => label)).toEqual([
      'Likely',
      'Possible or better',
      'Doubtful or better',
    ])
  })

  it('sorts by level, with unknown last', () => {
    const players = [undefined, 'doubtful', 'likely', 'unlikely', 'possible'].map((interest) => ({
      interest,
    }))
    const order = (direction) =>
      sortPlayers(players, { field: 'interest', direction }).map(({ interest }) => interest)
    expect(order('desc')).toEqual(['likely', 'possible', 'doubtful', 'unlikely', undefined])
    expect(order('asc')).toEqual(['unlikely', 'doubtful', 'possible', 'likely', undefined])
  })
})
