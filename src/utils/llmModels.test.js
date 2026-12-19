import { describe, expect, it, vi } from 'vitest'
import { fetchLlmModels, filterModels } from './llmModels'

const store = { openaiApiKey: 'sk-test', openaiBaseUrl: 'https://example.com/v1', openaiModel: '' }

describe('fetchLlmModels', () => {
  it('POSTs the LLM headers and returns the model list', async () => {
    const fetchImpl = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ models: ['a', 'b'] }),
    })
    await expect(fetchLlmModels(store, fetchImpl)).resolves.toEqual(['a', 'b'])
    const [url, opts] = fetchImpl.mock.calls[0]
    expect(url).toBe('/api/llm/models')
    expect(opts.method).toBe('POST')
    expect(opts.headers['X-OpenAI-Api-Key']).toBe('sk-test')
    expect(opts.headers['X-OpenAI-Base-URL']).toBe('https://example.com/v1')
  })

  it("throws the backend's error message", async () => {
    const fetchImpl = vi.fn().mockResolvedValue({
      ok: false,
      status: 400,
      json: async () => ({ error: 'no API key provided' }),
    })
    await expect(fetchLlmModels(store, fetchImpl)).rejects.toThrow('no API key provided')
  })

  it('falls back to a generic message for non-JSON errors', async () => {
    const fetchImpl = vi.fn().mockResolvedValue({
      ok: false,
      status: 502,
      json: async () => {
        throw new Error('not json')
      },
    })
    await expect(fetchLlmModels(store, fetchImpl)).rejects.toThrow('HTTP 502')
  })
})

describe('filterModels', () => {
  it('filters case-insensitively and passes through on empty input', () => {
    const models = ['gpt-5', 'GPT-4o-mini', 'claude-x']
    expect(filterModels(models, 'gpt')).toEqual(['gpt-5', 'GPT-4o-mini'])
    expect(filterModels(models, '  ')).toBe(models)
  })
})
