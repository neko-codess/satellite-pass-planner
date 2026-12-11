import { useEffect, useMemo, useRef, useState } from 'react'
import { NO_SATELLITES, NO_STATIONS, NO_TARGETS } from '../lib/empty'
import { useAccess, usePasses, useSatellites, useStations, useTargets } from '../api/hooks'
import { findConflicts } from '../lib/conflicts'
import { rgb } from '../lib/colors'
import { formatDuration, formatTime } from '../lib/time'
import { matchesSatellite, useStore } from '../state/store'
import { ErrorState, Skeleton } from './DataState'
import { TimelineChart, type TimelineItem, type TimelineRow } from './TimelineChart'
import { useLookups } from './names'

/** Builds timeline rows and bars from passes, access windows and the plan. */
export function Timeline() {
  const passes = usePasses()
  const access = useAccess()
  const stations = useStations().data ?? NO_STATIONS
  const targets = useTargets().data ?? NO_TARGETS
  const sats = useSatellites().data ?? NO_SATELLITES
  const { satName, satColor, stationName, targetName } = useLookups()
  const { window, cursor, setCursor, selection, select, timeMode, plan } = useStore()

  const ref = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(800)
  useEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(([e]) => e && setWidth(Math.floor(e.contentRect.width)))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const { rows, items } = useMemo(() => {
    const rows: TimelineRow[] = [
      ...stations.map((s) => ({ id: `st:${s.id}`, label: s.name, kind: 'station' as const })),
      ...targets.map((t) => ({ id: `tg:${t.id}`, label: t.name, kind: 'target' as const })),
    ]
    const visiblePasses = (passes.data ?? []).filter((p) => matchesSatellite(selection, p.satelliteId))
    const conflicts = findConflicts(visiblePasses.map((p) => ({ id: p.id, group: p.stationId, start: Date.parse(p.aos), end: Date.parse(p.los) })))
    const passById = new Map(visiblePasses.map((p) => [p.id, p]))

    const items: TimelineItem[] = visiblePasses.map((p) => ({
      id: p.id,
      rowId: `st:${p.stationId}`,
      start: Date.parse(p.aos),
      end: Date.parse(p.los),
      color: rgb(satColor(p.satelliteId)),
      label: `${satName(p.satelliteId)} over ${stationName(p.stationId)}\n${formatTime(p.aos, timeMode)} for ${formatDuration(p.durationSec)}, max ${p.maxElevation.toFixed(1)}°`,
      conflicts: conflicts.get(p.id)?.map((id) => satName(passById.get(id)?.satelliteId ?? id)),
    }))
    for (const a of access.data ?? []) {
      if (!matchesSatellite(selection, a.satelliteId)) continue
      items.push({
        id: a.id,
        rowId: `tg:${a.targetId}`,
        start: Date.parse(a.start),
        end: Date.parse(a.end),
        color: rgb(satColor(a.satelliteId), 0.75),
        label: `${satName(a.satelliteId)} can image ${targetName(a.targetId)}\n${formatTime(a.start, timeMode)}, best ${a.minOffNadir.toFixed(1)}° off-nadir, ${a.lookSide}`,
      })
    }
    if (plan) {
      const planSats = sats.filter((s) => plan.scheduled.some((p) => p.satelliteId === s.id))
      rows.unshift(...planSats.map((s) => ({ id: `plan:${s.id}`, label: `Plan: ${s.name}`, kind: 'satellite' as const })))
      for (const s of plan.scheduled) {
        items.push({
          id: `plan-img:${s.requestId}`, rowId: `plan:${s.satelliteId}`,
          start: Date.parse(s.imagingStart), end: Date.parse(s.imagingEnd) + 60_000, color: '#0f766e',
          label: `Image ${targetName(s.targetId)} (P${s.priority})`,
        })
        items.push({
          id: `plan-dl:${s.requestId}`, rowId: `plan:${s.satelliteId}`,
          start: Date.parse(s.downlink.aos), end: Date.parse(s.downlink.los), color: '#7c3aed',
          label: `Downlink ${targetName(s.targetId)} image via ${stationName(s.downlink.stationId)}`,
        })
      }
    }
    return { rows, items }
  }, [passes.data, access.data, stations, targets, sats, plan, selection, timeMode, satName, satColor, stationName, targetName])

  const onSelect = (it: TimelineItem) => {
    const p = passes.data?.find((x) => x.id === it.id)
    if (p) return select({ kind: 'pass', id: p.id, satelliteId: p.satelliteId, start: it.start, end: it.end })
    const a = access.data?.find((x) => x.id === it.id)
    if (a) return select({ kind: 'access', id: a.id, satelliteId: a.satelliteId, start: it.start, end: it.end })
    const s = plan?.scheduled.find((x) => it.id.endsWith(`:${x.requestId}`))
    if (s) select({ kind: 'plan', id: it.id, satelliteId: s.satelliteId, start: it.start, end: it.end })
  }

  const conflictCount = items.filter((i) => i.conflicts?.length).length

  return (
    <section className="timeline" aria-label="Timeline">
      <div className="timeline-head">
        <h2>Timeline</h2>
        <span className="muted small">Scroll to zoom, drag to pan, click a bar to select it, click empty space to move the time cursor.</span>
        {conflictCount > 0 && <span className="badge badge-bad" title="Overlapping passes at the same station">{conflictCount} conflicting passes</span>}
      </div>
      <div ref={ref} className="timeline-body">
        {passes.isPending ? <Skeleton rows={4} label="Loading timeline" />
          : passes.isError ? <ErrorState error={passes.error} onRetry={() => passes.refetch()} />
            : (
              <TimelineChart rows={rows} items={items} start={window.start} end={window.end} cursor={cursor}
                selectedId={selection && selection.kind !== 'satellite' ? selection.id : undefined}
                onSelect={onSelect} onCursor={setCursor} timeMode={timeMode} width={width} />
            )}
      </div>
    </section>
  )
}
