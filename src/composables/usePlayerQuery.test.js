import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { usePlayerQuery } from './usePlayerQuery'

let scope
let pending
const request = ref(null)
const ask = vi.fn(
  (_request, { signal }) =>
    new Promise((resolve, reject) => {
      pending.push({ resolve, reject, signal })
    })
)
const open = () => scope.run(() => usePlayerQuery(request, ask))
const answer = async (index, value) => {
  pending[index].resolve(value)
  await flushPromises()
}

beforeEach(() => {
  vi.useFakeTimers()
  ask.mockClear()
  pending = []
  request.value = { name: 'a' }
  scope = effectScope()
})
afterEach(() => {
  scope.stop()
  vi.useRealTimers()
})

it('asks at once the first time, then only when the request rests', async () => {
  const { result } = open()
  await answer(0, 'A')
  expect(result.value).toBe('A')
  request.value = { name: 'b' }
  await vi.advanceTimersByTimeAsync(50)
  request.value = { name: 'c' }
  await vi.advanceTimersByTimeAsync(100)
  expect(ask.mock.calls.map(([asked]) => asked.name)).toEqual(['a', 'c'])
  expect(result.value).toBe('A') // until the answer
  await answer(1, 'C')
  expect(result.value).toBe('C')
})

it('drops the answer to a request that is no longer the last', async () => {
  const { result } = open()
  request.value = { name: 'b' }
  await flushPromises()
  expect(pending[0].signal.aborted).toBe(true)
  await answer(1, 'B')
  await answer(0, 'A')
  expect(result.value).toBe('B')
})

it('says when it is slow, and when it failed', async () => {
  const { error, isSlow, reload, result } = open()
  await vi.advanceTimersByTimeAsync(200)
  expect(isSlow.value).toBe(false)
  await vi.advanceTimersByTimeAsync(100)
  expect(isSlow.value).toBe(true)
  pending[0].reject(new Error('HTTP 500'))
  await flushPromises()
  expect([error.value, isSlow.value]).toEqual(['HTTP 500', false])
  reload()
  await answer(1, 'A')
  expect([error.value, result.value]).toEqual(['', 'A'])
})

it('asks nothing for no request', async () => {
  const { result } = open()
  await answer(0, 'A')
  request.value = null
  await flushPromises()
  expect(result.value).toBeNull()
  expect(ask).toHaveBeenCalledTimes(1)
})
