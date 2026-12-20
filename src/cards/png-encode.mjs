import { zlibSync } from 'fflate'

// Lossless PNG encoder. Browsers' canvas.toBlob PNG favours speed over size; this picks the
// best scanline filter per row and deflates at maximum level, which typically saves a
// further 20–40% on card images without changing a single pixel.

const CRC_TABLE = new Uint32Array(256).map((_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})

function crc32(bytes, crc = 0xffffffff) {
  for (let i = 0; i < bytes.length; i++) crc = CRC_TABLE[(crc ^ bytes[i]) & 0xff] ^ (crc >>> 8)
  return crc
}

function chunk(type, data) {
  const out = new Uint8Array(12 + data.length)
  const view = new DataView(out.buffer)
  view.setUint32(0, data.length)
  for (let i = 0; i < 4; i++) out[4 + i] = type.charCodeAt(i)
  out.set(data, 8)
  view.setUint32(8 + data.length, (crc32(data, crc32(out.subarray(4, 8))) ^ 0xffffffff) >>> 0)
  return out
}

function paeth(a, b, c) {
  const p = a + b - c
  const pa = Math.abs(p - a)
  const pb = Math.abs(p - b)
  const pc = Math.abs(p - c)
  return pa <= pb && pa <= pc ? a : pb <= pc ? b : c
}

/** Encodes RGBA pixels (as from getImageData) losslessly. Opaque images are stored as RGB. */
export function encodePng({ width, height, data }) {
  let opaque = true
  for (let i = 3; i < data.length; i += 4) {
    if (data[i] !== 255) {
      opaque = false
      break
    }
  }
  const bpp = opaque ? 3 : 4
  const stride = width * bpp
  let pixels = data
  if (opaque) {
    pixels = new Uint8Array(width * height * 3)
    for (let i = 0, j = 0; i < data.length; i += 4, j += 3) {
      pixels[j] = data[i]
      pixels[j + 1] = data[i + 1]
      pixels[j + 2] = data[i + 2]
    }
  }

  const raw = new Uint8Array((stride + 1) * height)
  const candidates = Array.from({ length: 5 }, () => new Uint8Array(stride))
  const zero = new Uint8Array(stride)
  for (let y = 0; y < height; y++) {
    const row = pixels.subarray(y * stride, (y + 1) * stride)
    const above = y ? pixels.subarray((y - 1) * stride, y * stride) : zero
    let best = 0
    let bestScore = Infinity
    for (let f = 0; f < 5; f++) {
      const out = candidates[f]
      let score = 0
      for (let i = 0; i < stride; i++) {
        const left = i >= bpp ? row[i - bpp] : 0
        const upLeft = i >= bpp ? above[i - bpp] : 0
        const predictor =
          f === 0 ? 0
          : f === 1 ? left
          : f === 2 ? above[i]
          : f === 3 ? (left + above[i]) >> 1
          : paeth(left, above[i], upLeft)
        const value = (row[i] - predictor) & 0xff
        out[i] = value
        score += value < 128 ? value : 256 - value
      }
      if (score < bestScore) {
        bestScore = score
        best = f
      }
    }
    raw[y * (stride + 1)] = best
    raw.set(candidates[best], y * (stride + 1) + 1)
  }

  const header = new Uint8Array(13)
  const headerView = new DataView(header.buffer)
  headerView.setUint32(0, width)
  headerView.setUint32(4, height)
  header.set([8, opaque ? 2 : 6, 0, 0, 0], 8)
  const signature = new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10])
  return new Blob(
    [signature, chunk('IHDR', header), chunk('IDAT', zlibSync(raw, { level: 9 })), chunk('IEND', new Uint8Array())],
    { type: 'image/png' }
  )
}
