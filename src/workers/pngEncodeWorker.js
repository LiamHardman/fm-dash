// Runs the lossless PNG encoder (scanline filtering + deflate level 9) off the main thread.
import { encodePng } from '../cards/png-encode.mjs'

self.onmessage = ({ data: { id, width, height, buffer } }) => {
  try {
    const blob = encodePng({ width, height, data: new Uint8ClampedArray(buffer) })
    self.postMessage({ id, blob })
  } catch (error) {
    self.postMessage({ id, error: error?.message || 'PNG encoding failed.' })
  }
}
