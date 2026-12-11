import { lerpLon, splitAtAntimeridian, type LonLat } from '../src/lib/antimeridian'
import { findConflicts } from '../src/lib/conflicts'
import { toCSV } from '../src/lib/csv'
import { formatDuration, formatTime } from '../src/lib/time'
import { periodMinutes, validateTLE } from '../src/lib/tle'
import { positionAt } from '../src/lib/track'
import { satellites } from './fixtures'

describe('splitAtAntimeridian', () => {
  it.each<[string, LonLat[], number[]]>([
    ['no crossing: one segment', [[170, 0], [175, 1], [179, 2]], [3]],
    ['eastward crossing +179 -> -179', [[175, 0], [179, 1], [-179, 2], [-175, 3]], [2, 2]],
    ['westward crossing -179 -> +179', [[-175, 0], [-179, 1], [179, 2]], [2, 1]],
    ['two crossings', [[179, 0], [-179, 1], [-178, 2], [179, 3]], [1, 2, 1]],
    ['big jump that is not a crossing stays', [[0, 0], [170, 1]], [2]],
    ['empty', [], []],
  ])('%s', (_name, points, sizes) => {
    expect(splitAtAntimeridian(points).map((s) => s.length)).toEqual(sizes)
  })

  it('interpolates longitude the short way across 180', () => {
    expect(lerpLon(179, -179, 0.5)).toBeCloseTo(-180)
    expect(lerpLon(170, -170, 0.25)).toBeCloseTo(175)
    expect(lerpLon(10, 20, 0.5)).toBeCloseTo(15)
  })
})

describe('time formatting', () => {
  it('formats UTC as operators expect', () => {
    expect(formatTime('2026-12-08T03:14:05Z')).toBe('2026-12-08 03:14:05Z')
    expect(formatTime('not a date')).toBe('—')
  })
  it.each([[512, '8m 32s'], [45, '45s'], [3725, '1h 2m 5s'], [0, '0s'], [-3, '0s']])('duration %i -> %s', (s, want) => {
    expect(formatDuration(s)).toBe(want)
  })
})

describe('findConflicts', () => {
  it('only flags overlaps at the same station', () => {
    const c = findConflicts([
      { id: 'a', group: 'tokyo', start: 0, end: 10 },
      { id: 'b', group: 'tokyo', start: 5, end: 15 },
      { id: 'c', group: 'tokyo', start: 15, end: 20 }, // touches b, no overlap
      { id: 'd', group: 'svalbard', start: 0, end: 30 }, // other station
    ])
    expect(c.get('a')).toEqual(['b'])
    expect(c.get('b')).toEqual(['a'])
    expect(c.has('c')).toBe(false)
    expect(c.has('d')).toBe(false)
  })
})

describe('TLE helpers', () => {
  const iss = satellites[0]!
  it('accepts a valid TLE, with or without a name', () => {
    expect(validateTLE(`${iss.line1}\n${iss.line2}`)).toBeNull()
    expect(validateTLE(`ISS\n${iss.line1}\n${iss.line2}\n`)).toBeNull()
  })
  it('explains what is wrong', () => {
    expect(validateTLE('hello')).toMatch(/Paste one TLE/)
    expect(validateTLE(`${iss.line1.slice(0, 60)}\n${iss.line2}`)).toMatch(/69 characters/)
    expect(validateTLE(`${iss.line2}\n${iss.line1}`)).toMatch(/must start with "1 "/)
    expect(validateTLE(`${iss.line1}\n${satellites[1]!.line2}`)).toMatch(/different satellites/)
  })
  it('computes the period from mean motion (ISS ~93 min)', () => {
    expect(periodMinutes(iss.line2)).toBeCloseTo(92.9, 1)
  })
})

describe('positionAt', () => {
  it('interpolates between samples, across the antimeridian', () => {
    // From +179 to -179 is a 2-degree step east across 180, not 358 west.
    const pts: [number, number, number, number][] = [[0, 10, 179, 400], [60, 12, -179, 402]]
    const p = positionAt(pts, 15_000)! // a quarter of the way
    expect(p.lat).toBeCloseTo(10.5)
    expect(p.lon).toBeCloseTo(179.5)
    expect(positionAt(pts, 45_000)!.lon).toBeCloseTo(-179.5)
    expect(positionAt(pts, -1000)).toBeNull()
  })
})

describe('toCSV', () => {
  it('quotes values with commas and quotes', () => {
    expect(toCSV(['a', 'b'], [['x, y', 'say "hi"']])).toBe('a,b\n"x, y","say ""hi"""\n')
  })
})
