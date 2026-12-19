import { llmRequestHeaders } from './llmHeaders'

/**
 * Fetches the model IDs the configured LLM provider offers, via the backend's
 * /api/llm/models (the browser can't call the provider directly: CORS, and a custom
 * base URL must go through the backend's SSRF-hardened client). Uses the same key and
 * base-URL headers as the AI features, so the list matches what they will talk to.
 * Throws an Error carrying the backend's message on failure.
 */
export async function fetchLlmModels(uiStore, fetchImpl = fetch) {
  const res = await fetchImpl('/api/llm/models', {
    method: 'POST',
    headers: llmRequestHeaders(uiStore),
  })
  let body = null
  try {
    body = await res.json()
  } catch {
    // non-JSON (e.g. a proxy error page) – handled below
  }
  if (!res.ok) {
    throw new Error(body?.error || `Could not load models (HTTP ${res.status})`)
  }
  return Array.isArray(body?.models) ? body.models : []
}

/** Case-insensitive substring filter for the model picker. */
export function filterModels(models, needle) {
  const q = (needle || '').trim().toLowerCase()
  if (!q) return models
  return models.filter((m) => m.toLowerCase().includes(q))
}
