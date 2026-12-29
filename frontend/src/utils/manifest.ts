import { ParseManifest } from '../../wailsjs/go/main/App'

export const maxBatchImages = 10_000
export const maxManifestBytes = 1024 * 1024

// Only the native parser interprets Docker references, comments and line numbers.
export async function readManifest(source: string | File) {
  if (typeof source === 'string') return ParseManifest(source)
  if (!/\.(txt|list)$/i.test(source.name)) throw new Error('extension')
  if (source.size > maxManifestBytes) throw new Error('tooLarge')
  const bytes = await source.arrayBuffer()
  let text: string
  try {
    text = new TextDecoder('utf-8', {fatal:true}).decode(bytes)
  } catch {
    throw new Error('encoding')
  }
  return ParseManifest(text)
}
