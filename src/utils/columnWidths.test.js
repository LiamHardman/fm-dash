import { describe, expect, it } from 'vitest'
import { fillColumnWidths } from './columnWidths'

const columns = [
  { name: 'name', width: 200, style: 'overflow: hidden;' },
  { name: 'inf', width: 62, style: '' },
  { name: 'club', width: 158, style: '' },
  { name: 'PAC', width: 48, style: 'text-align: center;' },
  { name: 'SHO', width: 48, style: '' },
]

// Works out the generated CSS for a container of the given width.
const widthsAt = (container, scale = 1) =>
  fillColumnWidths(columns).map(({ style }) => {
    const css = style.match(/^width: (.*?);/)[1]
    const js = css
      .replaceAll('100cqw', container)
      .replaceAll('var(--table-scale, 1)', scale)
      .replaceAll('px', '')
      .replaceAll('calc', '')
      .replaceAll('max(', 'Math.max(')
      .replace(/clamp\(/g, 'clamp(')
    return new Function('clamp', `return ${js}`)((lo, v, hi) => Math.min(Math.max(lo, v), hi))
  })

describe('fillColumnWidths', () => {
  it('keeps the base widths when there is no room to spare', () => {
    expect(widthsAt(400)).toEqual([200, 62, 158, 48, 48])
  })

  it('gives spare width to the text columns first', () => {
    const [name, inf, club, pac] = widthsAt(516 + 85)
    expect(name).toBeCloseTo(250, 1)
    expect(club).toBeCloseTo(193, 1)
    expect([inf, pac]).toEqual([62, 48])
  })

  it('splits the rest evenly and fills the container exactly', () => {
    const widths = widthsAt(516 + 170 + 100)
    expect(widths).toEqual([300, 62, 228, 98, 98])
    expect(widths.reduce((a, b) => a + b)).toBe(786)
  })

  it('enlarges every column by the table scale and still fills the container', () => {
    expect(widthsAt(786 * 1.5, 1.5)).toEqual([450, 93, 342, 147, 147])
  })

  it('keeps each column style and uses the same one for the header', () => {
    const [name] = fillColumnWidths(columns)
    expect(name.style).toContain('overflow: hidden;')
    expect(name.headerStyle).toBe(name.style)
  })
})
