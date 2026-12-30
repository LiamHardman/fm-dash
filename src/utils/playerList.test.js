import { expect, it } from 'vitest'
import { playersFromList } from './playerList.js'

it('gives numbers, lists and texts whatever the server left out', () => {
  const [player] = playersFromList([
    {
      uid: 1,
      age: '25',
      wageAmount: '1200',
      overall: 71,
      mediaHandling: 'Media-friendly',
      attributes: { Finishing: '17' },
      performancePercentiles: { Global: { percentiles: { Goals: 92.4 } } },
    },
  ])
  expect(player).toMatchObject({
    ...{ age: 25, wageAmount: 1200, Overall: 71, pac: 0, gk: 0, personality: '' },
    ...{ shortPositions: [], roleSpecificOveralls: [], numericAttributes: {} },
    media_handling: 'Media-friendly',
    attributes: { Finishing: '17' },
    performancePercentiles: { Global: { Goals: 92.4 } },
  })
  expect(playersFromList(undefined)).toEqual([])
})
