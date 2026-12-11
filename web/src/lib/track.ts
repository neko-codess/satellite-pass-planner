import type { TrackPoint } from '../api/types'
import { lerpLon } from './antimeridian'

/** Index of the last point with time <= t (binary search), or -1. */
export function indexAt(points: TrackPoint[], tSec: number): number {
  let lo = 0
  let hi = points.length - 1
  if (hi < 0 || points[0]![0] > tSec) return -1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (points[mid]![0] <= tSec) lo = mid
    else hi = mid - 1
  }
  return lo
}

/** Satellite position at time t, interpolated between the two nearest samples. */
export function positionAt(points: TrackPoint[], tMs: number): { lat: number; lon: number; altKm: number } | null {
  const t = tMs / 1000
  const i = indexAt(points, t)
  if (i < 0) return null
  const a = points[i]!
  const b = points[i + 1]
  if (!b) return a[0] === t ? { lat: a[1], lon: a[2], altKm: a[3] } : null
  const f = (t - a[0]) / (b[0] - a[0])
  return { lat: a[1] + (b[1] - a[1]) * f, lon: lerpLon(a[2], b[2], f), altKm: a[3] + (b[3] - a[3]) * f }
}

/** Path points [lon, lat] between two times. */
export function pathBetween(points: TrackPoint[], fromMs: number, toMs: number): [number, number][] {
  const from = fromMs / 1000
  const to = toMs / 1000
  const out: [number, number][] = []
  for (const p of points) if (p[0] >= from && p[0] <= to) out.push([p[2], p[1]])
  return out
}
