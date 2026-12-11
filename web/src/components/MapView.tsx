// The map: MapLibre draws the free CARTO base map; Deck.gl draws the data
// layers on top with WebGL, attached as a map control (MapboxOverlay).
// Loaded lazily (big libraries).

import { NO_SATELLITES, NO_STATIONS, NO_TARGETS } from '../lib/empty'
import { useMemo } from 'react'
import { PathLayer, ScatterplotLayer, TextLayer } from '@deck.gl/layers'
import type { PickingInfo } from '@deck.gl/core'
import { MapboxOverlay, type MapboxOverlayProps } from '@deck.gl/mapbox'
import { Map as BaseMap, useControl } from 'react-map-gl/maplibre'
import 'maplibre-gl/dist/maplibre-gl.css'
import { useSatellites, useStations, useTargets, useTracks } from '../api/hooks'
import { splitAtAntimeridian } from '../lib/antimeridian'
import { satColor } from '../lib/colors'
import { formatTime } from '../lib/time'
import { pathBetween, positionAt } from '../lib/track'
import { periodMinutes } from '../lib/tle'
import { useStore } from '../state/store'
import { ErrorState } from './DataState'

const BASEMAP = 'https://basemaps.cartocdn.com/gl/positron-gl-style/style.json'
const INITIAL_VIEW = { longitude: 40, latitude: 25, zoom: 1.05 }
const FONT = 'Inter, system-ui, -apple-system, Segoe UI, Roboto, sans-serif'

interface TrackSeg { path: [number, number][]; color: [number, number, number]; satId: string; name: string }
interface SatPos { position: [number, number]; color: [number, number, number]; satId: string; name: string; altKm: number; lat: number; lon: number }

/** Deck.gl as a MapLibre control, so both share one camera and one canvas stack. */
function DeckOverlay(props: MapboxOverlayProps) {
  const overlay = useControl<MapboxOverlay>(() => new MapboxOverlay(props))
  overlay.setProps(props)
  return null
}

export default function MapView() {
  const tracks = useTracks()
  const sats = useSatellites().data ?? NO_SATELLITES
  const stations = useStations().data ?? NO_STATIONS
  const targets = useTargets().data ?? NO_TARGETS
  const { cursor, selection, select, timeMode } = useStore()

  const satInfo = useMemo(() => new Map(sats.map((s, i) => [s.id, { s, color: satColor(i) }])), [sats])
  const focusId = selection ? (selection.kind === 'satellite' ? selection.id : selection.satelliteId) : null

  const { segments, positions, highlight } = useMemo(() => {
    const segments: TrackSeg[] = []
    const positions: SatPos[] = []
    let highlight: TrackSeg[] = []
    for (const tr of tracks.data ?? []) {
      const info = satInfo.get(tr.satelliteId)
      if (!info) continue
      // Ground track for the next 3 orbits from the time cursor.
      const span = 3 * periodMinutes(info.s.line2) * 60_000
      for (const path of splitAtAntimeridian(pathBetween(tr.points, cursor, cursor + span))) {
        if (path.length > 1) segments.push({ path, color: info.color, satId: tr.satelliteId, name: info.s.name })
      }
      const p = positionAt(tr.points, cursor)
      if (p) positions.push({ position: [p.lon, p.lat], color: info.color, satId: tr.satelliteId, name: info.s.name, altKm: p.altKm, lat: p.lat, lon: p.lon })
      // The selected pass / access window as a thick segment.
      if (selection && selection.kind !== 'satellite' && selection.satelliteId === tr.satelliteId) {
        highlight = splitAtAntimeridian(pathBetween(tr.points, selection.start - 60_000, selection.end + 60_000))
          .map((path) => ({ path, color: info.color, satId: tr.satelliteId, name: info.s.name }))
      }
    }
    return { segments, positions, highlight }
  }, [tracks.data, satInfo, cursor, selection])

  const dim = (id: string) => (focusId && focusId !== id ? 60 : 230)

  const layers = [
    new PathLayer<TrackSeg>({
      id: 'tracks', data: segments, getPath: (d) => d.path, widthUnits: 'pixels', getWidth: (d) => (d.satId === focusId ? 2.5 : 1.5),
      getColor: (d) => [...d.color, dim(d.satId)], pickable: true, updateTriggers: { getColor: focusId, getWidth: focusId },
    }),
    new PathLayer<TrackSeg>({
      id: 'highlight', data: highlight, getPath: (d) => d.path, widthUnits: 'pixels', getWidth: 7,
      getColor: (d) => [...d.color, 255], capRounded: true, jointRounded: true,
    }),
    new ScatterplotLayer({
      id: 'stations', data: stations, getPosition: (d) => [d.lon, d.lat], radiusUnits: 'pixels', getRadius: 5,
      getFillColor: [30, 41, 59], getLineColor: [255, 255, 255], stroked: true, lineWidthUnits: 'pixels', getLineWidth: 1.5, pickable: true,
    }),
    new ScatterplotLayer({
      id: 'targets', data: targets, getPosition: (d) => [d.lon, d.lat], radiusUnits: 'pixels', getRadius: 5,
      getFillColor: [255, 255, 255], getLineColor: [220, 38, 38], stroked: true, lineWidthUnits: 'pixels', getLineWidth: 2.5, pickable: true,
    }),
    new TextLayer({
      id: 'labels', data: [...stations.map((s) => ({ ...s, kind: 'station' })), ...targets.map((t) => ({ ...t, kind: 'target' }))],
      getPosition: (d) => [d.lon, d.lat], getText: (d) => d.name, getSize: 11, getPixelOffset: [0, -13],
      getColor: (d) => (d.kind === 'station' ? [30, 41, 59] : [185, 28, 28]), fontWeight: 600, fontFamily: FONT,
      outlineWidth: 3, outlineColor: [255, 255, 255], fontSettings: { sdf: true },
    }),
    new ScatterplotLayer<SatPos>({
      id: 'satellites', data: positions, getPosition: (d) => d.position, radiusUnits: 'pixels',
      getRadius: (d) => (d.satId === focusId ? 9 : 7), getFillColor: (d) => [...d.color, 255],
      getLineColor: [255, 255, 255], stroked: true, lineWidthUnits: 'pixels', getLineWidth: 2, pickable: true,
      updateTriggers: { getRadius: focusId },
    }),
    new TextLayer<SatPos>({
      id: 'sat-labels', data: positions, getPosition: (d) => d.position, getText: (d) => d.name, getSize: 11,
      getPixelOffset: [0, 15], getColor: (d) => [...d.color, 255], fontWeight: 700, fontFamily: FONT,
      outlineWidth: 3, outlineColor: [255, 255, 255], fontSettings: { sdf: true },
    }),
  ]

  const getTooltip = ({ object, layer }: PickingInfo) => {
    if (!object || !layer) return null
    if (layer.id === 'satellites') {
      const d = object as SatPos
      return { text: `${d.name}\n${formatTime(cursor, timeMode)}\nlat ${d.lat.toFixed(2)}°, lon ${d.lon.toFixed(2)}°\nalt ${d.altKm.toFixed(0)} km` }
    }
    if (layer.id === 'tracks') return { text: `${(object as TrackSeg).name}: next 3 orbits` }
    const p = object as { name: string; lat: number; lon: number; minElevation?: number }
    const kind = layer.id === 'stations' ? `Ground station (min ${p.minElevation}°)` : 'Imaging target'
    return { text: `${p.name}\n${kind}\nlat ${p.lat.toFixed(2)}°, lon ${p.lon.toFixed(2)}°` }
  }

  return (
    <div className="map-wrap" data-testid="map" data-selected={selection ? selection.kind + ':' + ('id' in selection ? selection.id : '') : ''}>
      <BaseMap
        initialViewState={INITIAL_VIEW}
        mapStyle={BASEMAP}
        style={{ position: 'absolute', inset: 0 }}
        dragRotate={false}
        touchPitch={false}
        renderWorldCopies={false}
        reuseMaps
      >
        <DeckOverlay
          interleaved={false}
          layers={layers}
          getTooltip={getTooltip}
          onClick={(info: PickingInfo) => {
            if (info.layer?.id === 'satellites' || info.layer?.id === 'tracks') {
              const id = (info.object as SatPos | TrackSeg).satId
              select(selection?.kind === 'satellite' && selection.id === id ? null : { kind: 'satellite', id })
            }
          }}
        />
      </BaseMap>
      {tracks.isError && <div className="map-overlay"><ErrorState error={tracks.error} onRetry={() => tracks.refetch()} /></div>}
      {tracks.isPending && <div className="map-overlay muted" role="status">Computing ground tracks…</div>}
      <div className="map-legend" aria-hidden="true">
        <span><i className="dot station" /> station</span>
        <span><i className="dot target" /> target</span>
        <span>line: next 3 orbits</span>
      </div>
    </div>
  )
}
