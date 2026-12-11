import { useMemo, useState } from 'react'
import { usePasses, useSatellites, useStations } from '../api/hooks'
import type { Pass } from '../api/types'
import { matchesSatellite, useStore } from '../state/store'
import { download, toCSV } from '../lib/csv'
import { formatDuration, formatTime } from '../lib/time'
import { Empty, ErrorState, Skeleton } from './DataState'
import { compare, SortHeader, useSort } from './SortHeader'
import { useLookups } from './names'

type Key = 'satellite' | 'station' | 'aos' | 'los' | 'duration' | 'maxElevation'

export function PassTable() {
  const passes = usePasses()
  const sats = useSatellites().data ?? []
  const stations = useStations().data ?? []
  const { satName, stationName, satColor } = useLookups()
  const { timeMode, selection, select } = useStore()

  const [satFilter, setSatFilter] = useState('')
  const [stationFilter, setStationFilter] = useState('')
  const [minEl, setMinEl] = useState(0)
  const { sort, toggle } = useSort<Key>({ key: 'aos', dir: 'asc' })

  const rows = useMemo(() => {
    const value = (p: Pass, k: Key) =>
      k === 'satellite' ? satName(p.satelliteId)
        : k === 'station' ? stationName(p.stationId)
          : k === 'aos' ? p.aos
            : k === 'los' ? p.los
              : k === 'duration' ? p.durationSec
                : p.maxElevation
    return (passes.data ?? [])
      .filter((p) => (!satFilter || p.satelliteId === satFilter) && (!stationFilter || p.stationId === stationFilter))
      .filter((p) => p.maxElevation >= minEl && matchesSatellite(selection, p.satelliteId))
      .sort((a, b) => compare(value(a, sort.key), value(b, sort.key), sort.dir))
  }, [passes.data, satFilter, stationFilter, minEl, selection, sort, satName, stationName])

  const exportCSV = () =>
    download('passes.csv', toCSV(
      ['satellite', 'station', 'aos_utc', 'los_utc', 'duration_s', 'max_elevation_deg', 'clipped'],
      rows.map((p) => [satName(p.satelliteId), stationName(p.stationId), p.aos, p.los, p.durationSec, p.maxElevation,
        p.clippedStart || p.clippedEnd]),
    ))

  const choose = (p: Pass) =>
    select({ kind: 'pass', id: p.id, satelliteId: p.satelliteId, start: Date.parse(p.aos), end: Date.parse(p.los) })

  return (
    <section className="table-view" aria-label="Passes">
      <div className="toolbar">
        <label>
          Satellite
          <select aria-label="Filter by satellite" value={satFilter} onChange={(e) => setSatFilter(e.target.value)}>
            <option value="">All</option>
            {sats.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        </label>
        <label>
          Station
          <select aria-label="Filter by station" value={stationFilter} onChange={(e) => setStationFilter(e.target.value)}>
            <option value="">All</option>
            {stations.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        </label>
        <label>
          Min elevation °
          <input type="number" min={0} max={90} value={minEl} onChange={(e) => setMinEl(Number(e.target.value) || 0)} className="num-input" />
        </label>
        {selection?.kind === 'satellite' && (
          <button type="button" className="chip" onClick={() => select(null)}>
            Only {satName(selection.id)} ✕
          </button>
        )}
        <span className="count" aria-live="polite">{rows.length} passes</span>
        <button type="button" onClick={exportCSV} disabled={rows.length === 0}>Export CSV</button>
      </div>

      {passes.isPending ? <Skeleton label="Loading passes" />
        : passes.isError ? <ErrorState error={passes.error} onRetry={() => passes.refetch()} />
          : rows.length === 0 ? (
            <Empty title="No passes match.">
              {(passes.data ?? []).length === 0 ? 'Add a ground station or a satellite to see contact windows.' : 'Loosen the filters above.'}
            </Empty>
          ) : (
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <SortHeader label="Satellite" k="satellite" sort={sort} onSort={toggle} />
                    <SortHeader label="Station" k="station" sort={sort} onSort={toggle} />
                    <SortHeader label="AOS" k="aos" sort={sort} onSort={toggle} />
                    <SortHeader label="LOS" k="los" sort={sort} onSort={toggle} />
                    <SortHeader label="Duration" k="duration" sort={sort} onSort={toggle} numeric />
                    <SortHeader label="Max el." k="maxElevation" sort={sort} onSort={toggle} numeric />
                  </tr>
                </thead>
                <tbody>
                  {rows.map((p) => {
                    const selected = selection?.kind === 'pass' && selection.id === p.id
                    return (
                      <tr
                        key={p.id}
                        data-testid="pass-row"
                        aria-selected={selected}
                        tabIndex={0}
                        className={selected ? 'selected' : undefined}
                        onClick={() => choose(p)}
                        onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), choose(p))}
                      >
                        <td><span className="swatch" style={{ background: `rgb(${satColor(p.satelliteId).join(' ')})` }} />{satName(p.satelliteId)}</td>
                        <td>{stationName(p.stationId)}</td>
                        <td className="mono">{p.clippedStart && <span title="Already in progress at the window start">⇤ </span>}{formatTime(p.aos, timeMode)}</td>
                        <td className="mono">{formatTime(p.los, timeMode)}{p.clippedEnd && <span title="Still in progress at the window end"> ⇥</span>}</td>
                        <td className="num">{formatDuration(p.durationSec)}</td>
                        <td className="num">{p.maxElevation.toFixed(1)}°</td>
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
