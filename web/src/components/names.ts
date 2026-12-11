import { useMemo } from 'react'
import { useSatellites, useStations, useTargets } from '../api/hooks'
import { satColor } from '../lib/colors'

/** Lookup maps from ids to display names and colours, shared by many views. */
export function useLookups() {
  const sats = useSatellites().data
  const stations = useStations().data
  const targets = useTargets().data
  return useMemo(() => {
    const satName = new Map(sats?.map((s) => [s.id, s.name]))
    const satIndex = new Map(sats?.map((s, i) => [s.id, i]))
    return {
      satName: (id: string) => satName.get(id) ?? id,
      satColor: (id: string) => satColor(satIndex.get(id) ?? 0),
      stationName: (id: string) => stations?.find((s) => s.id === id)?.name ?? id,
      targetName: (id: string) => targets?.find((t) => t.id === id)?.name ?? id,
    }
  }, [sats, stations, targets])
}
