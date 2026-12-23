// Builds the request headers shared by all three LLM features (Chatbot, Ask the scout,
// Scout Report): the existing BYOK API key header, plus the optional configurable
// endpoint/model headers (map decision, see .scratch/llm-refinements/issues/
// 01-configurable-llm-endpoint-and-model.md). Omits the base-url/model headers
// entirely when unset, rather than sending them empty, so the backend's own
// per-field-default fallback behavior is exercised the same way either way.
export function llmRequestHeaders(uiStore) {
  const headers = {
    'Content-Type': 'application/json',
    'X-OpenAI-Api-Key': uiStore.openaiApiKey,
  }
  if (uiStore.openaiBaseUrl) headers['X-OpenAI-Base-URL'] = uiStore.openaiBaseUrl
  if (uiStore.openaiModel) headers['X-OpenAI-Model'] = uiStore.openaiModel
  const reveal = llmRevealValue(uiStore)
  if (reveal) headers['X-FMDash-LLM-Reveal'] = reveal
  return headers
}

/**
 * The X-FMDash-LLM-Reveal value: which save-only values the AI features may use, following
 * Settings > Display (Show CA / Show PA / Show hidden attributes), so the assistant never
 * talks about values the manager has chosen not to see. Empty when none are shown.
 */
export function llmRevealValue(uiStore) {
  const shown = []
  if (uiStore.showCA) shown.push('ca')
  if (uiStore.showPA) shown.push('pa')
  if (uiStore.showHiddenAttributes) shown.push('hidden')
  return shown.join(',')
}
