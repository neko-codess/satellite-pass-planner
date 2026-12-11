// TanStack Query hooks: fetching, caching, loading and error states,
// retries and refetching after changes, in one place.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, del, post } from './client'
import type {
  AccessWindow, Config, ImagingRequest, Pass, Plan, Satellite, Station, Target, Track,
} from './types'
import { useStore } from '../state/store'

const qs = (params: Record<string, string | number>) =>
  new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)])).toString()

export const useConfig = () => useQuery({ queryKey: ['config'], queryFn: () => api<Config>('/api/config'), staleTime: Infinity })

export const useSatellites = () => useQuery({ queryKey: ['satellites'], queryFn: () => api<Satellite[]>('/api/satellites') })
export const useStations = () => useQuery({ queryKey: ['stations'], queryFn: () => api<Station[]>('/api/stations') })
export const useTargets = () => useQuery({ queryKey: ['targets'], queryFn: () => api<Target[]>('/api/targets') })
export const useRequests = () => useQuery({ queryKey: ['requests'], queryFn: () => api<ImagingRequest[]>('/api/requests') })

function useWindowParams() {
  const { start, end } = useStore((s) => s.window)
  return { start: new Date(start).toISOString(), end: new Date(end).toISOString() }
}

// Computed data depends on the catalogue, so its query keys start with
// 'computed' and every catalogue change invalidates them all at once.
export function useTracks() {
  const w = useWindowParams()
  return useQuery({
    queryKey: ['computed', 'tracks', w],
    queryFn: () => api<{ tracks: Track[] }>(`/api/tracks?${qs({ ...w, step: 60 })}`).then((r) => r.tracks),
    staleTime: 5 * 60_000,
  })
}

export function usePasses() {
  const w = useWindowParams()
  return useQuery({
    queryKey: ['computed', 'passes', w],
    queryFn: () => api<{ passes: Pass[] }>(`/api/passes?${qs(w)}`).then((r) => r.passes),
    staleTime: 5 * 60_000,
  })
}

export function useAccess() {
  const w = useWindowParams()
  const { minOffNadir, maxOffNadir } = useStore((s) => s.offNadir)
  return useQuery({
    queryKey: ['computed', 'access', w, minOffNadir, maxOffNadir],
    queryFn: () =>
      api<{ windows: AccessWindow[] }>(`/api/access?${qs({ ...w, minOffNadir, maxOffNadir })}`).then((r) => r.windows),
    staleTime: 5 * 60_000,
  })
}

function useCatalogMutation<TIn, TOut>(fn: (v: TIn) => Promise<TOut>, key: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: [key] })
      qc.invalidateQueries({ queryKey: ['computed'] })
      useStore.getState().setPlan(null) // the old plan no longer matches the catalogue
    },
  })
}

export const useAddSatellite = () =>
  useCatalogMutation((v: { tle: string } | { noradId: number }) => post<Satellite>('/api/satellites', v), 'satellites')
export const useDeleteSatellite = () => useCatalogMutation((id: string) => del(`/api/satellites/${encodeURIComponent(id)}`), 'satellites')
export const useAddStation = () => useCatalogMutation((v: Omit<Station, 'id'>) => post<Station>('/api/stations', v), 'stations')
export const useDeleteStation = () => useCatalogMutation((id: string) => del(`/api/stations/${encodeURIComponent(id)}`), 'stations')
export const useAddTarget = () => useCatalogMutation((v: Omit<Target, 'id'>) => post<Target>('/api/targets', v), 'targets')
export const useDeleteTarget = () => useCatalogMutation((id: string) => del(`/api/targets/${encodeURIComponent(id)}`), 'targets')
export const useAddRequest = () =>
  useCatalogMutation((v: Omit<ImagingRequest, 'id'>) => post<ImagingRequest>('/api/requests', v), 'requests')
export const useDeleteRequest = () => useCatalogMutation((id: string) => del(`/api/requests/${encodeURIComponent(id)}`), 'requests')

export function useReset() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => post('/api/reset'),
    onSuccess: () => {
      useStore.getState().setPlan(null)
      useStore.getState().select(null)
      qc.invalidateQueries()
    },
  })
}

export function useGeneratePlan() {
  const w = useWindowParams()
  const { minOffNadir, maxOffNadir } = useStore((s) => s.offNadir)
  return useMutation({
    mutationFn: () => post<Plan>('/api/plan', { ...w, minOffNadir, maxOffNadir }),
    onSuccess: (plan) => useStore.getState().setPlan(plan),
  })
}
