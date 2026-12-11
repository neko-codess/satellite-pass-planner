// The antimeridian is longitude +-180 (in the Pacific). When a ground
// track crosses it, consecutive points jump from about +179 to -179.
// Drawn as one line, that jump becomes a stripe across the whole map.
// Fix: split the track into separate segments at every such jump.

export type LonLat = [number, number]

/** Splits a path wherever two consecutive points differ by more than 180 degrees of longitude. */
export function splitAtAntimeridian<T extends LonLat>(points: T[]): T[][] {
  const segments: T[][] = []
  let current: T[] = []
  for (let i = 0; i < points.length; i++) {
    const p = points[i]!
    const prev = points[i - 1]
    if (prev && Math.abs(p[0] - prev[0]) > 180) {
      if (current.length > 0) segments.push(current)
      current = []
    }
    current.push(p)
  }
  if (current.length > 0) segments.push(current)
  return segments
}

/** Interpolates longitude the short way round, across +-180 if needed. Result in [-180, 180). */
export function lerpLon(a: number, b: number, f: number): number {
  let d = b - a
  if (d > 180) d -= 360
  if (d < -180) d += 360
  const v = a + d * f
  return ((((v + 180) % 360) + 360) % 360) - 180
}
