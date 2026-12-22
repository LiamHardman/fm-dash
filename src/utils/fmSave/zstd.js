// Fast zstd for the large frames of a save: zstddec (the reference decoder as WebAssembly)
// decodes game_db several times faster than fzstd (plain JavaScript).
//
// zstddec reports no errors: a damaged frame makes its stream stop advancing. So everything is
// checked here, and any failure returns undefined; the caller then decodes with fzstd, which
// also stays the decoder where WebAssembly is unavailable and the source of error messages.

// Below this many compressed bytes fzstd is fast enough not to start WebAssembly.
export const WASM_MIN_COMPRESSED = 256 * 1024
const PIECE_BYTES = 1024 * 1024
// zstd makes progress on every call: a run of empty outputs means the frame is damaged.
const MAX_EMPTY_OUTPUTS = 16

let loading

function loadDecoder() {
  loading ??= import('zstddec/stream')
    .then(async ({ ZSTDDecoder }) => {
      const decoder = new ZSTDDecoder()
      await decoder.init()
      return decoder
    })
    .catch(() => undefined)
  return loading
}

/**
 * Decompress one large frame piece by piece: onChunk sees every chunk in order (at most 128 KiB
 * each) and may throw to stop. Unlike decompressLarge this cannot hand over to fzstd half way, so
 * a damaged frame throws.
 * @returns {Promise<boolean>} false, with onChunk never called, when fzstd should do it instead
 */
export async function streamLarge(compressed, onChunk) {
  if (compressed.length < WASM_MIN_COMPRESSED) return false
  const decoder = await loadDecoder()
  if (!decoder) return false
  let empty = 0
  for (const chunk of decoder.decodeStreaming(pieces(compressed))) {
    if (chunk.length > 0) {
      empty = 0
      onChunk(chunk)
    } else if (++empty > MAX_EMPTY_OUTPUTS) {
      throw new Error('the zstd frame is damaged')
    }
  }
  return true
}

function* pieces(bytes) {
  for (let at = 0; at < bytes.length; at += PIECE_BYTES) yield bytes.subarray(at, at + PIECE_BYTES)
}

/**
 * Decompress one large frame.
 * @param {Uint8Array} compressed exactly one zstd frame
 * @param {number|undefined} expectedSize the declared size; undefined when unknown
 * @param {number} cap the most bytes to accept
 * @returns {Promise<Uint8Array|undefined>} undefined when fzstd should decode it instead
 */
export async function decompressLarge(compressed, expectedSize, cap) {
  if (compressed.length < WASM_MIN_COMPRESSED) return undefined
  const decoder = await loadDecoder()
  if (!decoder) return undefined
  const limit = Math.min(expectedSize ?? cap, cap)
  // Written straight into one output when the size is known, so nothing is held twice.
  const out = expectedSize === undefined ? undefined : new Uint8Array(limit)
  const parts = []
  let produced = 0
  let empty = 0
  try {
    for (const chunk of decoder.decodeStreaming(pieces(compressed))) {
      if (chunk.length === 0) {
        if (++empty > MAX_EMPTY_OUTPUTS) return undefined
        continue
      }
      empty = 0
      if (produced + chunk.length > limit) return undefined
      if (out) out.set(chunk, produced)
      else parts.push(chunk)
      produced += chunk.length
    }
  } catch {
    return undefined
  }
  if (out) return produced === limit ? out : undefined
  const joined = new Uint8Array(produced)
  let at = 0
  for (const part of parts) {
    joined.set(part, at)
    at += part.length
  }
  return joined
}
