export function formatBytes(bytes: number): string {
  if (bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const k = 1024
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  const value = bytes / Math.pow(k, i)
  return `${value.toFixed(i === 0 ? 0 : 2)} ${units[i]}`
}

export function formatDuration(seconds: number): string {
  const s = Math.floor(seconds)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  const pad = (n: number) => n.toString().padStart(2, '0')
  if (h > 0) {
    return `${pad(h)}:${pad(m)}:${pad(sec)}`
  }
  return `${pad(m)}:${pad(sec)}`
}

export function formatSpeed(bytesPerSecond: number): string {
  if (bytesPerSecond === 0) return '0 B/s'
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s']
  const k = 1024
  const i = Math.floor(Math.log(bytesPerSecond) / Math.log(k))
  const value = bytesPerSecond / Math.pow(k, i)
  return `${value.toFixed(2)} ${units[i]}`
}

export function parseImageName(input: string): { name: string; tag: string } {
  const lastColon = input.lastIndexOf(':')
  if (lastColon === -1 || lastColon === 0) {
    return { name: input, tag: 'latest' }
  }
  // If the part after colon contains '/', it's part of the registry/name, not a tag
  const afterColon = input.substring(lastColon + 1)
  if (afterColon.includes('/')) {
    return { name: input, tag: 'latest' }
  }
  return {
    name: input.substring(0, lastColon),
    tag: afterColon || 'latest',
  }
}
