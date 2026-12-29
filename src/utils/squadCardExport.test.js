import { unzipSync } from 'fflate'
import { describe, expect, it } from 'vitest'
import { cardFileName, inferGameYear, squadZipName, zipCardImages } from './squadCardExport'

describe('squadCardExport', () => {
  it('infers the in-game year from contract end minus days remaining', () => {
    expect(inferGameYear([{ contractEnd: '2027-06-30', contractDays: 365 }])).toBe(2026)
    expect(
      inferGameYear([
        { contractEnd: '2027-06-30', contractDays: 0 },
        { contractEnd: '2031-01-10', contractDays: 20 },
      ])
    ).toBe(2030)
    expect(inferGameYear([{ name: 'No contract' }])).toBeNull()
  })

  it('names the zip after the team, year and table view', () => {
    expect(squadZipName('Arsenal', 2026, 'firstTeam')).toBe('Arsenal 2026 First Team.zip')
    expect(squadZipName('Brighton & Hove Albion', 2027, 'others')).toBe(
      'Brighton & Hove Albion 2027 Youth & Reserves.zip'
    )
    expect(squadZipName('A/B: C', null, 'all')).toBe('A_B_ C All.zip')
  })

  it('names each card after the player and their age', () => {
    expect(cardFileName({ name: 'Bukayo Saka', age: '23' })).toBe('Bukayo Saka (23)')
    expect(cardFileName({ name: 'Bukayo Saka', age: 23 })).toBe('Bukayo Saka (23)')
    expect(cardFileName({ name: 'Bukayo Saka' })).toBe('Bukayo Saka')
    expect(cardFileName({ name: 'Bukayo Saka', age: '-' })).toBe('Bukayo Saka')
  })

  it('stores one image per player and numbers repeated names', () => {
    const zip = zipCardImages([
      { name: 'Bukayo Saka', data: new Uint8Array([1]), extension: 'webp' },
      { name: 'John Smith', data: new Uint8Array([2]), extension: 'webp' },
      { name: 'John Smith', data: new Uint8Array([3]), extension: 'png' },
    ])
    const files = unzipSync(zip)
    expect(Object.keys(files)).toEqual([
      'Bukayo Saka.webp',
      'John Smith.webp',
      'John Smith (2).png',
    ])
    expect(files['John Smith (2).png']).toEqual(new Uint8Array([3]))
  })
})
