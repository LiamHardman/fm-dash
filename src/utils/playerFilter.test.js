import { expect, it } from 'vitest'
import { hasNoClub } from './playerFilter.js'

it.each([
  ['', true],
  [undefined, true],
  ['Free Agent', true],
  ['Freedom FC', false],
])('treats a club of %j as a free agent: %s', (club, expected) => {
  expect(hasNoClub({ club })).toBe(expected)
})
