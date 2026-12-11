import { useReset } from '../api/hooks'
import { formatTime } from '../lib/time'
import { useStore } from '../state/store'

export function Header() {
  const { window, timeMode, setTimeMode } = useStore()
  const reset = useReset()
  return (
    <header className="app-header">
      <h1>
        <span aria-hidden="true">🛰</span> Satellite Pass Planner
      </h1>
      <span className="window-label" title="Planning window">
        {formatTime(window.start, timeMode)} → {formatTime(window.end, timeMode)}
      </span>
      <div className="header-actions">
        <div className="segmented" role="group" aria-label="Time zone">
          <button type="button" aria-pressed={timeMode === 'utc'} onClick={() => setTimeMode('utc')}>UTC</button>
          <button type="button" aria-pressed={timeMode === 'local'} onClick={() => setTimeMode('local')}>Local</button>
        </div>
        <button type="button" onClick={() => reset.mutate()} disabled={reset.isPending}
          title="Restore the demo satellites, stations, targets and requests (shared by all visitors)">
          {reset.isPending ? 'Resetting…' : 'Reset demo'}
        </button>
        <a className="muted small" href="https://github.com/neko-codess/satellite-pass-planner" target="_blank" rel="noreferrer">GitHub</a>
      </div>
    </header>
  )
}
