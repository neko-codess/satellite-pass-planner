import type { AccessWindow, Pass, Satellite, Station, Target } from '../src/api/types'

export const satellites: Satellite[] = [
  { id: '25544', name: 'ISS (ZARYA)', noradId: 25544, epoch: '2026-12-10T13:12:38Z', ageDays: 0.5,
    line1: '1 25544U 98067A   26344.55044189  .00007326  00000+0  13703-3 0  9999',
    line2: '2 25544  51.6300 147.2492 0007198 114.5231 245.6509 15.49820634599093' },
  { id: '39634', name: 'SENTINEL-1A', noradId: 39634, epoch: '2026-12-02T00:00:00Z', ageDays: 9,
    line1: '1 39634U 14016A   26344.79917693  .00001290  00000+0  26660-3 0  9991',
    line2: '2 39634  98.1573 349.5655 0001384  88.7414 271.3946 14.61993329675787' },
]

export const stations: Station[] = [
  { id: 'tokyo', name: 'Tokyo', lat: 35.68, lon: 139.77, altM: 40, minElevation: 10 },
  { id: 'svalbard', name: 'Svalbard', lat: 78.23, lon: 15.39, altM: 450, minElevation: 5 },
]

export const targets: Target[] = [{ id: 'mt-fuji', name: 'Mt Fuji', lat: 35.36, lon: 138.73 }]

const pass = (sat: string, station: string, aos: string, minutes: number, maxEl: number): Pass => {
  const start = Date.parse(aos)
  return {
    id: `${sat}|${station}|${start / 1000}`, satelliteId: sat, stationId: station,
    aos, los: new Date(start + minutes * 60_000).toISOString().replace('.000', ''),
    durationSec: minutes * 60, maxElevation: maxEl, maxElevationTime: aos, clippedStart: false, clippedEnd: false,
  }
}

// Note: the two Svalbard passes overlap (a conflict); the Tokyo pass is alone.
export const passes: Pass[] = [
  pass('39634', 'svalbard', '2026-12-11T05:00:00Z', 10, 40),
  pass('25544', 'tokyo', '2026-12-11T03:37:04Z', 5, 23),
  pass('25544', 'svalbard', '2026-12-11T05:04:00Z', 8, 15),
]

export const access: AccessWindow[] = [
  { id: '39634|mt-fuji|1', satelliteId: '39634', targetId: 'mt-fuji', start: '2026-12-11T08:27:09Z', end: '2026-12-11T08:28:39Z',
    durationSec: 90, bestTime: '2026-12-11T08:28:39Z', minOffNadir: 15.02, lookSide: 'right', ascending: true, clippedStart: false, clippedEnd: false },
]
