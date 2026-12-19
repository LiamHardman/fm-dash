import { describe, expect, it } from 'vitest'
import { llmRequestHeaders, llmRevealValue } from './llmHeaders.js'

const store = (overrides = {}) => ({
  openaiApiKey: 'sk-test',
  openaiBaseUrl: '',
  openaiModel: '',
  showCA: false,
  showPA: false,
  showHiddenAttributes: false,
  ...overrides,
})

describe('llmRequestHeaders', () => {
  it('sends no reveal header while CA, PA and hidden attributes are hidden', () => {
    expect(llmRequestHeaders(store())).toEqual({
      'Content-Type': 'application/json',
      'X-OpenAI-Api-Key': 'sk-test',
    })
  })

  it('lists the save-only values the manager shows', () => {
    expect(llmRequestHeaders(store({ showPA: true, showHiddenAttributes: true }))).toMatchObject({
      'X-FMDash-LLM-Reveal': 'pa,hidden',
    })
    expect(llmRevealValue(store({ showCA: true, showPA: true, showHiddenAttributes: true }))).toBe(
      'ca,pa,hidden'
    )
  })
})
