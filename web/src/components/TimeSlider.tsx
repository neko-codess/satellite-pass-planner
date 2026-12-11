import { useEffect } from 'react'
import { useStore } from '../state/store'
import { formatTime } from '../lib/time'

/** Time cursor control: drag through the window, or play (10 minutes per second). */
export function TimeSlider() {
  const { window, cursor, setCursor, playing, setPlaying, timeMode } = useStore()

  useEffect(() => {
    if (!playing) return
    const id = setInterval(() => {
      const s = useStore.getState()
      if (s.cursor >= s.window.end) s.setPlaying(false)
      else s.setCursor(s.cursor + 60_000)
    }, 100)
    return () => clearInterval(id)
  }, [playing])

  return (
    <div className="time-slider">
      <button type="button" onClick={() => setPlaying(!playing)} aria-pressed={playing} className="play-btn"
        aria-label={playing ? 'Pause' : 'Play'}>
        {playing ? '❚❚' : '▶'}
      </button>
      <input type="range" aria-label="Time cursor" min={window.start} max={window.end} step={60_000} value={cursor}
        onChange={(e) => setCursor(Number(e.target.value))} />
      <output className="mono" aria-live="off">{formatTime(cursor, timeMode)}</output>
      <button type="button" onClick={() => setCursor(Date.now())}>Now</button>
    </div>
  )
}
