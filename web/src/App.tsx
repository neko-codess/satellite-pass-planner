import { lazy, Suspense, useState } from 'react'
import { AccessTable } from './components/AccessTable'
import { Header } from './components/Header'
import { PassTable } from './components/PassTable'
import { PlanView } from './components/PlanView'
import { SidePanel } from './components/SidePanel'
import { Timeline } from './components/Timeline'
import { TimeSlider } from './components/TimeSlider'

// The map pulls in WebGL libraries (~1 MB), so it loads in its own chunk.
const MapView = lazy(() => import('./components/MapView'))

const BOTTOM = ['Passes', 'Access', 'Plan'] as const
type Bottom = (typeof BOTTOM)[number]

export default function App() {
  const [bottom, setBottom] = useState<Bottom>('Passes')
  return (
    <div className="app">
      <Header />
      <SidePanel />
      <main className="center">
        <div className="map-area">
          <Suspense fallback={<div className="map-wrap map-overlay muted">Loading map…</div>}>
            <MapView />
          </Suspense>
        </div>
        <TimeSlider />
        <Timeline />
      </main>
      <section className="bottom">
        <div role="tablist" aria-label="Results" className="tabs">
          {BOTTOM.map((t) => (
            <button key={t} role="tab" aria-selected={bottom === t} className={bottom === t ? 'active' : undefined} onClick={() => setBottom(t)}>
              {t === 'Access' ? 'Imaging access' : t}
            </button>
          ))}
        </div>
        <div role="tabpanel" className="bottom-body">
          {bottom === 'Passes' && <PassTable />}
          {bottom === 'Access' && <AccessTable />}
          {bottom === 'Plan' && <PlanView />}
        </div>
      </section>
    </div>
  )
}
