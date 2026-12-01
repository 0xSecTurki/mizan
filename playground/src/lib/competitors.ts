import pako from 'pako'
import brotliPromise from 'brotli-wasm'
import { init as initZstd, compress as zstdCompress } from '@bokuweb/zstd-wasm'

type Brotli = Awaited<typeof brotliPromise>

export interface Codecs {
  brotli: Brotli | null
  zstd: boolean
}

export async function loadCodecs(): Promise<Codecs> {
  const [brotli, zstd] = await Promise.all([
    brotliPromise.catch(() => null),
    initZstd().then(
      () => true,
      () => false,
    ),
  ])
  return { brotli, zstd }
}

export function compressedSizes(src: Uint8Array, c: Codecs): [string, number][] {
  const sizes: [string, number][] = [
    ['gzip -9', pako.gzip(src, { level: 9 }).length],
    ['zlib -9', pako.deflate(src, { level: 9 }).length],
  ]
  if (c.brotli) sizes.push(['brotli -q 11', c.brotli.compress(src, { quality: 11 }).length])
  if (c.zstd) sizes.push(['zstd -19', zstdCompress(src, 19).length])
  return sizes
}
