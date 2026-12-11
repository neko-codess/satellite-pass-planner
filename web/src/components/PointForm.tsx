import { useState } from 'react'

export interface PointValues {
  name: string
  lat: number
  lon: number
  minElevation?: number
}

/** Shared form for ground stations (with min elevation) and targets. */
export function PointForm({
  label, withElevation, onSubmit, pending,
}: {
  label: string
  withElevation?: boolean
  pending?: boolean
  onSubmit: (v: PointValues, done: () => void, fail: (msg: string) => void) => void
}) {
  const [name, setName] = useState('')
  const [lat, setLat] = useState('')
  const [lon, setLon] = useState('')
  const [minEl, setMinEl] = useState('10')
  const [error, setError] = useState<string | null>(null)
  const id = label.toLowerCase().replace(/\W+/g, '-')

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    const v = { name: name.trim(), lat: Number(lat), lon: Number(lon), minElevation: Number(minEl) }
    if (!v.name) return setError('Name is required.')
    if (lat === '' || !(v.lat >= -90 && v.lat <= 90)) return setError('Latitude must be between -90 and 90.')
    if (lon === '' || !(v.lon >= -180 && v.lon <= 180)) return setError('Longitude must be between -180 and 180.')
    if (withElevation && !(v.minElevation >= 0 && v.minElevation <= 60)) return setError('Minimum elevation must be 0 to 60°.')
    setError(null)
    onSubmit(
      v,
      () => { setName(''); setLat(''); setLon('') },
      (msg) => setError(msg),
    )
  }

  return (
    <form onSubmit={submit} className="form-block point-form" aria-label={label}>
      <div className="grid-form">
        <label htmlFor={`${id}-name`}>Name</label>
        <input id={`${id}-name`} value={name} onChange={(e) => setName(e.target.value)} />
        <label htmlFor={`${id}-lat`}>Lat °</label>
        <input id={`${id}-lat`} inputMode="decimal" value={lat} onChange={(e) => setLat(e.target.value)} placeholder="35.68" />
        <label htmlFor={`${id}-lon`}>Lon °</label>
        <input id={`${id}-lon`} inputMode="decimal" value={lon} onChange={(e) => setLon(e.target.value)} placeholder="139.77" />
        {withElevation && (
          <>
            <label htmlFor={`${id}-minel`}>Min el. °</label>
            <input id={`${id}-minel`} inputMode="decimal" value={minEl} onChange={(e) => setMinEl(e.target.value)} />
          </>
        )}
      </div>
      <button type="submit" disabled={pending}>{pending ? 'Adding…' : label}</button>
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>
  )
}
