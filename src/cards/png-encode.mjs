import { zlibSync } from 'fflate'

// Lossless PNG encoder. Browsers' canvas PNG favours speed over size; this picks the best scanline
// filter per row first, which makes card images around 15% smaller without changing a pixel.
// The browser's own zlib then compresses them: it is several times faster than one in JavaScript.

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

async function deflate(bytes) {
  if (typeof CompressionStream === 'undefined') return zlibSync(bytes, { level: 6 })
  const stream = new Blob([bytes]).stream().pipeThrough(new CompressionStream('deflate'))
  return new Uint8Array(await new Response(stream).arrayBuffer())
}

/**
 * Writes `row` through each of PNG's five filters into `out`, and returns the one with the lowest
 * sum of absolute differences. One pass over all five, as this runs for every byte of the image.
 */
function filterRow(row, above, bpp, out) {
  const [none, sub, up, average, paeth] = out
  let s0 = 0
  let s1 = 0
  let s2 = 0
  let s3 = 0
  let s4 = 0
  for (let i = 0; i < row.length; i++) {
    const x = row[i]
    const b = above[i]
    const a = i >= bpp ? row[i - bpp] : 0
    const c = i >= bpp ? above[i - bpp] : 0
    const pa = Math.abs(b - c)
    const pb = Math.abs(a - c)
    const pc = Math.abs(a + b - 2 * c)
    const nearest = pa <= pb && pa <= pc ? a : pb <= pc ? b : c
    none[i] = x
    sub[i] = x - a
    up[i] = x - b
    average[i] = x - ((a + b) >> 1)
    paeth[i] = x - nearest
    // Shifting out and back reads the low byte as signed.
    s0 += Math.abs((x << 24) >> 24)
    s1 += Math.abs(((x - a) << 24) >> 24)
    s2 += Math.abs(((x - b) << 24) >> 24)
    s3 += Math.abs(((x - ((a + b) >> 1)) << 24) >> 24)
    s4 += Math.abs(((x - nearest) << 24) >> 24)
  }
  const scores = [s0, s1, s2, s3, s4]
  return scores.indexOf(Math.min(...scores))
}

/** Encodes RGBA pixels (as from getImageData) losslessly. Opaque images are stored as RGB. */
export async function encodePng({ width, height, data }) {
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
    const best = filterRow(row, above, bpp, candidates)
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
    [signature, chunk('IHDR', header), chunk('IDAT', await deflate(raw)), chunk('IEND', new Uint8Array())],
    { type: 'image/png' }
  )
}
