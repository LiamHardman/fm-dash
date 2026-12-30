// Extra width that text columns can use, in px, before their content stops filling it.
const TEXT_GROWTH = { name: 100, position: 100, club: 70 }
// Columns that gain nothing from extra width.
const FIXED = new Set(['inf', 'trend'])
// A width in px, enlarged with the rest of the table (see tableScale.js).
const scaled = (px) => `${px}px * var(--table-scale, 1)`

/**
 * Sizes the player table's columns to fill its container (`cqw` units). Width beyond the
 * columns' base widths goes to the name, position and club first; once those have what they
 * need, the rest is split evenly between the other columns.
 *
 * @param columns column definitions with a base `width` in px
 */
export function fillColumnWidths(columns) {
  const total = columns.reduce((sum, c) => sum + c.width, 0)
  const textGrowth = columns.reduce((sum, c) => sum + (TEXT_GROWTH[c.name] ?? 0), 0)
  const others = columns.filter((c) => !TEXT_GROWTH[c.name] && !FIXED.has(c.name)).length

  return columns.map((column) => {
    let width = `calc(${scaled(column.width)})`
    const growth = TEXT_GROWTH[column.name]
    if (growth) {
      const share = (growth / textGrowth).toFixed(4)
      width = `calc(${width} + clamp(0px, (100cqw - ${scaled(total)}) * ${share}, ${scaled(growth)}))`
    } else if (!FIXED.has(column.name)) {
      width = `calc(${width} + max(0px, (100cqw - ${scaled(total + textGrowth)}) / ${others}))`
    }
    const style = `width: ${width}; min-width: ${width}; max-width: ${width}; ${column.style}`
    return { ...column, style, headerStyle: style }
  })
}
