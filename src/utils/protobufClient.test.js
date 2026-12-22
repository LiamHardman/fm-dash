import protobuf from 'protobufjs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import protoDescriptor from './proto-descriptor.js'
import protobufClient from './protobufClient.js'

const GenericResponse = protobuf.Root.fromJSON(protoDescriptor).lookupType('api.GenericResponse')

const protobufResponse = (message) => {
  const bytes = GenericResponse.encode(GenericResponse.fromObject(message)).finish()
  return new Response(bytes, { headers: { 'Content-Type': 'application/x-protobuf' } })
}
const accepts = () => fetch.mock.calls.map(([, options]) => options.headers.Accept)
const get = () =>
  protobufClient.fetchWithProtobuf('/api/x', { method: 'GET' }, 'api.GenericResponse')

describe('protobufClient', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
    for (const level of ['error', 'warn']) vi.spyOn(console, level).mockImplementation(() => {})
    protobufClient.setProtobufEnabled(true)
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('decodes a protobuf response', async () => {
    fetch.mockResolvedValue(protobufResponse({ data: '{"player":{"uid":1}}' }))
    const response = await get()
    expect(JSON.parse(response.data)).toEqual({ player: { uid: 1 } })
    expect(response._protobuf).toEqual({ format: 'protobuf', payloadSize: expect.any(Number) })
    expect(accepts()).toEqual(['application/x-protobuf'])
  })

  it('takes JSON from a server without protobuf', async () => {
    fetch.mockResolvedValue(Response.json({ player: { uid: 1 } }))
    expect(await get()).toMatchObject({ player: { uid: 1 }, _protobuf: { format: 'json' } })
    fetch.mockResolvedValue(Response.json([1, 2]))
    expect((await get()).data).toEqual([1, 2])
  })

  it('asks for JSON when a protobuf response is damaged', async () => {
    fetch
      .mockResolvedValueOnce(
        new Response(new Uint8Array([255, 255, 255]), {
          headers: { 'Content-Type': 'application/x-protobuf' },
        })
      )
      .mockResolvedValueOnce(Response.json({ ok: true }))
    expect(await get()).toMatchObject({
      ok: true,
      _protobuf: { fallbackReason: 'protobuf_decode_failed' },
    })
    expect(accepts()).toEqual(['application/x-protobuf', 'application/json'])
  })

  it('asks for JSON when protobuf is turned off', async () => {
    protobufClient.setProtobufEnabled(false)
    fetch.mockResolvedValue(Response.json({ ok: true }))
    expect(await get()).toMatchObject({
      ok: true,
      _protobuf: { fallbackReason: 'client_disabled' },
    })
    expect(accepts()).toEqual(['application/json'])
  })

  it('reports an HTTP error without asking again', async () => {
    fetch.mockResolvedValue(new Response('', { status: 404, statusText: 'Not Found' }))
    await expect(get()).rejects.toThrow('HTTP 404: Not Found')
    expect(fetch).toHaveBeenCalledTimes(1)
  })
})
