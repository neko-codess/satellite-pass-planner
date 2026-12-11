// Time formatting. Data is always UTC; only the display changes.

export type TimeMode = 'utc' | 'local'

const pad = (n: number) => String(n).padStart(2, '0')

/** "2026-12-08 03:14:05Z" in UTC, or "2026-12-08 12:14:05" in local time. */
export function formatTime(iso: string | number | Date, mode: TimeMode = 'utc'): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  if (mode === 'utc') {
    return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())} ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}Z`
  }
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

/** Short time of day, for axis ticks: "03:14" (UTC or local). */
export function formatClock(ms: number, mode: TimeMode = 'utc'): string {
  const d = new Date(ms)
  return mode === 'utc' ? `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}` : `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** 512 -> "8m 32s", 3725 -> "1h 2m 5s", 45 -> "45s". */
export function formatDuration(totalSeconds: number): string {
  const s = Math.max(0, Math.round(totalSeconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  if (h > 0) return `${h}h ${m}m ${sec}s`
  if (m > 0) return `${m}m ${sec}s`
  return `${sec}s`
}

/** Value for <input type="datetime-local"> in UTC (we label it UTC). */
export function toInputUTC(ms: number): string {
  return new Date(ms).toISOString().slice(0, 16)
}
