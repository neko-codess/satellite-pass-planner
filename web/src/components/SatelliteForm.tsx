import { useState } from 'react'
import { useAddSatellite } from '../api/hooks'
import { validateTLE } from '../lib/tle'

/** Add a satellite by pasting a TLE (checked in the browser first) or by NORAD ID. */
export function SatelliteForm() {
  const add = useAddSatellite()
  const [tle, setTle] = useState('')
  const [norad, setNorad] = useState('')
  const [error, setError] = useState<string | null>(null)

  const submitTLE = (e: React.FormEvent) => {
    e.preventDefault()
    const problem = validateTLE(tle)
    setError(problem)
    if (problem) return
    add.mutate({ tle }, { onSuccess: () => setTle(''), onError: (err) => setError(err.message) })
  }

  const submitNorad = (e: React.FormEvent) => {
    e.preventDefault()
    const id = Number(norad)
    if (!Number.isInteger(id) || id <= 0) {
      setError('NORAD ID must be a positive whole number, e.g. 25544 for the ISS.')
      return
    }
    setError(null)
    add.mutate({ noradId: id }, { onSuccess: () => setNorad(''), onError: (err) => setError(err.message) })
  }

  return (
    <div className="form-block">
      <form onSubmit={submitTLE} aria-label="Add satellite by TLE">
        <label htmlFor="tle-input">Paste a TLE</label>
        <textarea
          id="tle-input"
          rows={3}
          spellCheck={false}
          value={tle}
          onChange={(e) => setTle(e.target.value)}
          placeholder={'ISS (ZARYA)\n1 25544U 98067A   ...\n2 25544  51.6...'}
          aria-invalid={!!error}
          aria-describedby={error ? 'sat-form-error' : undefined}
        />
        <button type="submit" disabled={add.isPending || tle.trim() === ''}>
          {add.isPending ? 'Adding…' : 'Add TLE'}
        </button>
      </form>
      <form onSubmit={submitNorad} className="row-form" aria-label="Add satellite by NORAD ID">
        <label htmlFor="norad-input">or NORAD ID</label>
        <input id="norad-input" inputMode="numeric" value={norad} onChange={(e) => setNorad(e.target.value)} placeholder="25544" />
        <button type="submit" disabled={add.isPending || norad.trim() === ''}>Fetch</button>
      </form>
      {error && <p id="sat-form-error" className="form-error" role="alert">{error}</p>}
    </div>
  )
}
