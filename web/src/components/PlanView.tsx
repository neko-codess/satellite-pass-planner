import { useGeneratePlan, useRequests } from '../api/hooks'
import { download, toCSV } from '../lib/csv'
import { formatTime } from '../lib/time'
import { useStore } from '../state/store'
import { Empty, ErrorState } from './DataState'
import { useLookups } from './names'

const REASONS: Record<string, string> = {
  no_access_before_deadline: 'No access before deadline',
  satellite_busy: 'Satellite busy',
  no_downlink_before_deadline: 'No downlink before deadline',
  station_conflict: 'Station conflict',
  unknown_target: 'Unknown target',
}

/** Phase 6: one-click plan. Greedy: high priority first, earliest deadline next. */
export function PlanView() {
  const generate = useGeneratePlan()
  const requests = useRequests().data ?? []
  const { plan, timeMode, select, selection } = useStore()
  const { satName, targetName, stationName } = useLookups()

  const exportJSON = () => plan && download('plan.json', JSON.stringify(plan, null, 2), 'application/json')
  const exportCSV = () =>
    plan && download('plan.csv', toCSV(
      ['request', 'target', 'priority', 'status', 'satellite', 'imaging_start_utc', 'downlink_station', 'downlink_aos_utc', 'reason'],
      [
        ...plan.scheduled.map((s) => [s.requestId, targetName(s.targetId), s.priority, 'scheduled', satName(s.satelliteId), s.imagingStart,
          stationName(s.downlink.stationId), s.downlink.aos, '']),
        ...plan.rejected.map((r) => [r.requestId, targetName(r.targetId), r.priority, 'rejected', '', '', '', '', r.reason]),
      ],
    ))

  return (
    <section className="table-view" aria-label="Plan">
      <div className="toolbar">
        <button type="button" className="primary" onClick={() => generate.mutate()} disabled={generate.isPending || requests.length === 0}>
          {generate.isPending ? 'Planning…' : plan ? 'Regenerate plan' : 'Generate plan'}
        </button>
        <span className="muted small">
          Greedy: priority 1 first, then earliest deadline. Each image needs a free satellite slot and a later ground contact before the deadline.
        </span>
        {plan && (
          <>
            <span className="count" data-testid="plan-summary">{plan.metrics.scheduled} of {plan.metrics.requested} scheduled</span>
            <button type="button" onClick={exportJSON}>Export JSON</button>
            <button type="button" onClick={exportCSV}>Export CSV</button>
          </>
        )}
      </div>

      {generate.isError ? <ErrorState error={generate.error} onRetry={() => generate.mutate()} />
        : !plan ? (
          <Empty title={requests.length === 0 ? 'No imaging requests yet.' : 'No plan yet.'}>
            {requests.length === 0 ? 'Add a request in the Requests tab on the left.' : 'Click "Generate plan" to schedule the requests.'}
          </Empty>
        ) : (
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>Request</th><th>Status</th><th>Satellite</th><th>Imaging (UTC)</th><th className="num">Off-nadir</th><th>Downlink</th><th>Reason</th>
                </tr>
              </thead>
              <tbody>
                {plan.scheduled.map((s) => {
                  const id = `plan-img:${s.requestId}`
                  const selected = selection?.kind === 'plan' && selection.id === id
                  const choose = () => select({ kind: 'plan', id, satelliteId: s.satelliteId, start: Date.parse(s.imagingStart), end: Date.parse(s.imagingEnd) })
                  return (
                    <tr key={s.requestId} data-testid="plan-row" data-status="scheduled" aria-selected={selected} tabIndex={0}
                      className={selected ? 'selected' : undefined} onClick={choose}
                      onKeyDown={(e) => e.key === 'Enter' && choose()}>
                      <td><span className={`prio prio-${s.priority}`}>P{s.priority}</span> {targetName(s.targetId)}</td>
                      <td><span className="badge badge-ok">scheduled</span></td>
                      <td>{satName(s.satelliteId)}</td>
                      <td className="mono">{formatTime(s.imagingStart, timeMode)}</td>
                      <td className="num">{s.offNadir.toFixed(1)}° {s.lookSide}</td>
                      <td>{stationName(s.downlink.stationId)} <span className="mono muted">{formatTime(s.downlink.aos, timeMode).slice(11)}</span></td>
                      <td />
                    </tr>
                  )
                })}
                {plan.rejected.map((r) => (
                  <tr key={r.requestId} data-testid="plan-row" data-status="rejected">
                    <td><span className={`prio prio-${r.priority}`}>P{r.priority}</span> {targetName(r.targetId)}</td>
                    <td><span className="badge badge-bad">rejected</span></td>
                    <td colSpan={4} className="muted">{r.message}</td>
                    <td><strong>{REASONS[r.reason] ?? r.reason}</strong></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
    </section>
  )
}
