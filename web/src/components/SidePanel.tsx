import { useState } from 'react'
import {
  useAddRequest, useAddStation, useAddTarget, useDeleteRequest, useDeleteSatellite, useDeleteStation,
  useDeleteTarget, useRequests, useSatellites, useStations, useTargets,
} from '../api/hooks'
import { useStore } from '../state/store'
import { formatTime, toInputUTC } from '../lib/time'
import { AgeBadge } from './AgeBadge'
import { Empty, ErrorState, Skeleton } from './DataState'
import { PointForm } from './PointForm'
import { SatelliteForm } from './SatelliteForm'
import { useLookups } from './names'

const TABS = ['Satellites', 'Stations', 'Targets', 'Requests'] as const
type Tab = (typeof TABS)[number]

export function SidePanel() {
  const [tab, setTab] = useState<Tab>('Satellites')
  return (
    <aside className="side-panel">
      <div role="tablist" aria-label="Catalogue" className="tabs">
        {TABS.map((t) => (
          <button key={t} role="tab" id={`tab-${t}`} aria-selected={tab === t} aria-controls={`panel-${t}`}
            className={tab === t ? 'active' : undefined} onClick={() => setTab(t)}>
            {t}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`} className="tab-body">
        {tab === 'Satellites' && <SatellitesTab />}
        {tab === 'Stations' && <StationsTab />}
        {tab === 'Targets' && <TargetsTab />}
        {tab === 'Requests' && <RequestsTab />}
      </div>
    </aside>
  )
}

function RemoveButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button type="button" className="icon-btn" aria-label={`Remove ${label}`} title={`Remove ${label}`} onClick={onClick}>✕</button>
  )
}

function SatellitesTab() {
  const q = useSatellites()
  const remove = useDeleteSatellite()
  const { selection, select } = useStore()
  const { satColor } = useLookups()
  return (
    <>
      {q.isPending ? <Skeleton rows={4} /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} />
        : q.data.length === 0 ? <Empty title="No satellites yet.">Paste a TLE below to add one.</Empty>
          : (
            <ul className="item-list">
              {q.data.map((s) => {
                const active = selection?.kind === 'satellite' && selection.id === s.id
                return (
                  <li key={s.id} className={active ? 'selected' : undefined}>
                    <button type="button" className="item-main" aria-pressed={active}
                      onClick={() => select(active ? null : { kind: 'satellite', id: s.id })}
                      title="Highlight this satellite and filter the tables">
                      <span className="swatch" style={{ background: `rgb(${satColor(s.id).join(' ')})` }} />
                      <span className="item-name">{s.name}</span>
                      <span className="muted">#{s.noradId}</span>
                    </button>
                    <AgeBadge days={s.ageDays} />
                    <RemoveButton label={s.name} onClick={() => remove.mutate(s.id)} />
                  </li>
                )
              })}
            </ul>
          )}
      <SatelliteForm />
    </>
  )
}

function StationsTab() {
  const q = useStations()
  const add = useAddStation()
  const remove = useDeleteStation()
  return (
    <>
      {q.isPending ? <Skeleton rows={4} /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} />
        : q.data.length === 0 ? <Empty title="No ground stations.">Add one below to see passes.</Empty>
          : (
            <ul className="item-list">
              {q.data.map((s) => (
                <li key={s.id}>
                  <span className="item-main static">
                    <span className="item-name">{s.name}</span>
                    <span className="muted">{s.lat.toFixed(2)}, {s.lon.toFixed(2)} · ≥{s.minElevation}°</span>
                  </span>
                  <RemoveButton label={s.name} onClick={() => remove.mutate(s.id)} />
                </li>
              ))}
            </ul>
          )}
      <PointForm label="Add station" withElevation pending={add.isPending}
        onSubmit={(v, done, fail) => add.mutate({ name: v.name, lat: v.lat, lon: v.lon, altM: 0, minElevation: v.minElevation ?? 10 },
          { onSuccess: done, onError: (e) => fail(e.message) })} />
    </>
  )
}

function TargetsTab() {
  const q = useTargets()
  const add = useAddTarget()
  const remove = useDeleteTarget()
  return (
    <>
      {q.isPending ? <Skeleton rows={4} /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} />
        : q.data.length === 0 ? <Empty title="No targets.">Add a place to image below.</Empty>
          : (
            <ul className="item-list">
              {q.data.map((t) => (
                <li key={t.id}>
                  <span className="item-main static">
                    <span className="item-name">{t.name}</span>
                    <span className="muted">{t.lat.toFixed(2)}, {t.lon.toFixed(2)}</span>
                  </span>
                  <RemoveButton label={t.name} onClick={() => remove.mutate(t.id)} />
                </li>
              ))}
            </ul>
          )}
      <PointForm label="Add target" pending={add.isPending}
        onSubmit={(v, done, fail) => add.mutate({ name: v.name, lat: v.lat, lon: v.lon },
          { onSuccess: done, onError: (e) => fail(e.message) })} />
    </>
  )
}

function RequestsTab() {
  const q = useRequests()
  const targets = useTargets().data ?? []
  const add = useAddRequest()
  const remove = useDeleteRequest()
  const { targetName } = useLookups()
  const { timeMode, window } = useStore()
  const [targetId, setTargetId] = useState('')
  const [priority, setPriority] = useState(2)
  const [deadline, setDeadline] = useState(toInputUTC(window.start + 24 * 3600_000))
  const [error, setError] = useState<string | null>(null)

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!targetId) return setError('Choose a target.')
    setError(null)
    add.mutate({ targetId, priority, deadline: new Date(deadline + ':00Z').toISOString() },
      { onError: (err) => setError(err.message) })
  }

  return (
    <>
      <p className="muted small">An imaging request asks for one image of a target before a deadline. Priority 1 is the most important.</p>
      {q.isPending ? <Skeleton rows={3} /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} />
        : q.data.length === 0 ? <Empty title="No imaging requests.">Create one below, then generate a plan.</Empty>
          : (
            <ul className="item-list">
              {[...q.data].sort((a, b) => a.priority - b.priority).map((r) => (
                <li key={r.id}>
                  <span className="item-main static">
                    <span className={`prio prio-${r.priority}`}>P{r.priority}</span>
                    <span className="item-name">{targetName(r.targetId)}</span>
                    <span className="muted">by {formatTime(r.deadline, timeMode)}</span>
                  </span>
                  <RemoveButton label={`request for ${targetName(r.targetId)}`} onClick={() => remove.mutate(r.id)} />
                </li>
              ))}
            </ul>
          )}
      <form onSubmit={submit} className="form-block" aria-label="Add imaging request">
        <div className="grid-form">
          <label htmlFor="rq-target">Target</label>
          <select id="rq-target" value={targetId} onChange={(e) => setTargetId(e.target.value)}>
            <option value="">Choose…</option>
            {targets.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
          <label htmlFor="rq-prio">Priority</label>
          <select id="rq-prio" value={priority} onChange={(e) => setPriority(Number(e.target.value))}>
            {[1, 2, 3, 4, 5].map((p) => <option key={p} value={p}>P{p}{p === 1 ? ' (highest)' : p === 5 ? ' (lowest)' : ''}</option>)}
          </select>
          <label htmlFor="rq-deadline">Deadline (UTC)</label>
          <input id="rq-deadline" type="datetime-local" value={deadline} onChange={(e) => setDeadline(e.target.value)} />
        </div>
        <button type="submit" disabled={add.isPending}>Add request</button>
        {error && <p className="form-error" role="alert">{error}</p>}
      </form>
    </>
  )
}
