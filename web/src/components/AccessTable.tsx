import { useMemo, useState } from 'react'
import { useAccess, useSatellites, useTargets } from '../api/hooks'
import type { AccessWindow } from '../api/types'
import { matchesSatellite, useStore } from '../state/store'
import { download, toCSV } from '../lib/csv'
import { formatDuration, formatTime } from '../lib/time'
import { Empty, ErrorState, Skeleton } from './DataState'
import { compare, SortHeader, useSort } from './SortHeader'
import { useLookups } from './names'

type Key = 'satellite' | 'target' | 'start' | 'duration' | 'offNadir' | 'side'

export function AccessTable() {
  const access = useAccess()
  const sats = useSatellites().data ?? []
  const targets = useTargets().data ?? []
  const { satName, targetName, satColor } = useLookups()
  const { timeMode, selection, select, offNadir, setOffNadir } = useStore()
  const [satFilter, setSatFilter] = useState('')
  const [targetFilter, setTargetFilter] = useState('')
  const [range, setRange] = useState(offNadir)
  const { sort, toggle } = useSort<Key>({ key: 'start', dir: 'asc' })

  const rows = useMemo(() => {
    const value = (a: AccessWindow, k: Key) =>
      k === 'satellite' ? satName(a.satelliteId)
        : k === 'target' ? targetName(a.targetId)
          : k === 'start' ? a.start
            : k === 'duration' ? a.durationSec
              : k === 'offNadir' ? a.minOffNadir
                : a.lookSide
    return (access.data ?? [])
      .filter((a) => (!satFilter || a.satelliteId === satFilter) && (!targetFilter || a.targetId === targetFilter))
      .filter((a) => matchesSatellite(selection, a.satelliteId))
      .sort((a, b) => compare(value(a, sort.key), value(b, sort.key), sort.dir))
  }, [access.data, satFilter, targetFilter, selection, sort, satName, targetName])

  const choose = (a: AccessWindow) =>
    select({ kind: 'access', id: a.id, satelliteId: a.satelliteId, start: Date.parse(a.start), end: Date.parse(a.end) })

  const applyRange = (e: React.FormEvent) => {
    e.preventDefault()
    if (range.minOffNadir >= 0 && range.maxOffNadir > range.minOffNadir && range.maxOffNadir <= 70) {
      setOffNadir(range.minOffNadir, range.maxOffNadir)
    }
  }
  const rangeValid = range.minOffNadir >= 0 && range.maxOffNadir > range.minOffNadir && range.maxOffNadir <= 70

  return (
    <section className="table-view" aria-label="Imaging access windows">
      <div className="toolbar">
        <label>
          Satellite
          <select aria-label="Filter by satellite" value={satFilter} onChange={(e) => setSatFilter(e.target.value)}>
            <option value="">All</option>
            {sats.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        </label>
        <label>
          Target
          <select aria-label="Filter by target" value={targetFilter} onChange={(e) => setTargetFilter(e.target.value)}>
            <option value="">All</option>
            {targets.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
        </label>
        <form onSubmit={applyRange} className="inline-form">
          <label>
            Off-nadir °
            <input type="number" className="num-input" aria-label="Minimum off-nadir" value={range.minOffNadir}
              onChange={(e) => setRange({ ...range, minOffNadir: Number(e.target.value) })} />
          </label>
          <span>to</span>
          <input type="number" className="num-input" aria-label="Maximum off-nadir" value={range.maxOffNadir}
            onChange={(e) => setRange({ ...range, maxOffNadir: Number(e.target.value) })} />
          <button type="submit" disabled={!rangeValid}>Apply</button>
        </form>
        <span className="count" aria-live="polite">{rows.length} windows</span>
        <button type="button" disabled={rows.length === 0} onClick={() =>
          download('access.csv', toCSV(
            ['satellite', 'target', 'start_utc', 'end_utc', 'duration_s', 'min_off_nadir_deg', 'look_side', 'direction'],
            rows.map((a) => [satName(a.satelliteId), targetName(a.targetId), a.start, a.end, a.durationSec, a.minOffNadir, a.lookSide,
              a.ascending ? 'ascending' : 'descending']),
          ))}>Export CSV</button>
      </div>

      {access.isPending ? <Skeleton label="Loading access windows" />
        : access.isError ? <ErrorState error={access.error} onRetry={() => access.refetch()} />
          : rows.length === 0 ? <Empty title="No imaging windows match.">Add a target or widen the off-nadir range.</Empty>
            : (
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <SortHeader label="Satellite" k="satellite" sort={sort} onSort={toggle} />
                      <SortHeader label="Target" k="target" sort={sort} onSort={toggle} />
                      <SortHeader label="Start" k="start" sort={sort} onSort={toggle} />
                      <th>End</th>
                      <SortHeader label="Duration" k="duration" sort={sort} onSort={toggle} numeric />
                      <SortHeader label="Min off-nadir" k="offNadir" sort={sort} onSort={toggle} numeric />
                      <SortHeader label="Look side" k="side" sort={sort} onSort={toggle} />
                      <th>Direction</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((a) => {
                      const selected = selection?.kind === 'access' && selection.id === a.id
                      return (
                        <tr key={a.id} data-testid="access-row" aria-selected={selected} tabIndex={0}
                          className={selected ? 'selected' : undefined}
                          onClick={() => choose(a)}
                          onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), choose(a))}>
                          <td><span className="swatch" style={{ background: `rgb(${satColor(a.satelliteId).join(' ')})` }} />{satName(a.satelliteId)}</td>
                          <td>{targetName(a.targetId)}</td>
                          <td className="mono">{formatTime(a.start, timeMode)}</td>
                          <td className="mono">{formatTime(a.end, timeMode)}</td>
                          <td className="num">{formatDuration(a.durationSec)}</td>
                          <td className="num">{a.minOffNadir.toFixed(1)}°</td>
                          <td>{a.lookSide}</td>
                          <td>{a.ascending ? '↑ ascending' : '↓ descending'}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
    </section>
  )
}
