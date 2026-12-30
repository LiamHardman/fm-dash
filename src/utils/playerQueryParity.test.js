import { readFileSync } from 'node:fs'
import { expect, it } from 'vitest'
import { playersFromList } from './playerList.js'
import { sortPlayers } from './playerSorting.js'
import { getFifaWeightedOverallByPosition } from './playerUtils.js'

// The players table sorts on the server for a Dataset and here for a squad, and both rate by card
// stats. src/api/player_query_test.go checks the server against the same file.
const { players, sorts } = JSON.parse(readFileSync('src/api/testdata/player_query.json', 'utf8'))
const list = playersFromList(structuredClone(players))

it.each(sorts)('sorts by $field $direction as the server does', (sort) => {
  const spec = { ...sort, goalkeeper: sort.goalkeeperView }
  expect(sortPlayers(list, spec).map(({ uid }) => uid)).toEqual(sort.uids)
})

it('rates by card stats as the server does', () => {
  expect(list.map(getFifaWeightedOverallByPosition)).toEqual(players.map((p) => p.cardOverall))
})
