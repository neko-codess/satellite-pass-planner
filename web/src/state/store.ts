// Client (UI) state shared by the map, tables and timeline. Server data
// lives in TanStack Query; only UI choices live here.
//
// Selection is the key idea: the table, map and timeline all read and
// write the same `selection`, so clicking a pass anywhere highlights it
// everywhere, and no component has to talk to another directly.

import { create } from 'zustand'
import type { TimeMode } from '../lib/time'
import type { Plan } from '../api/types'

export type Selection =
  | { kind: 'satellite'; id: string }
  | { kind: 'pass'; id: string; satelliteId: string; start: number; end: number }
  | { kind: 'access'; id: string; satelliteId: string; start: number; end: number }
  | { kind: 'plan'; id: string; satelliteId: string; start: number; end: number }
  | null

interface State {
  window: { start: number; end: number }
  cursor: number // time shown on the map (ms)
  playing: boolean
  timeMode: TimeMode
  selection: Selection
  offNadir: { minOffNadir: number; maxOffNadir: number }
  plan: Plan | null
  setWindow: (start: number, hours: number) => void
  setCursor: (t: number) => void
  setPlaying: (p: boolean) => void
  setTimeMode: (m: TimeMode) => void
  select: (s: Selection) => void
  setOffNadir: (min: number, max: number) => void
  setPlan: (p: Plan | null) => void
}

/** The window starts at "now" rounded down to 10 minutes, so visitors in the
 *  same 10 minutes share the server's cache. */
export function defaultWindowStart(now = Date.now()): number {
  return Math.floor(now / 600_000) * 600_000
}

export const useStore = create<State>((set) => ({
  window: { start: defaultWindowStart(), end: defaultWindowStart() + 48 * 3600_000 },
  cursor: Date.now(),
  playing: false,
  timeMode: 'utc',
  selection: null,
  offNadir: { minOffNadir: 15, maxOffNadir: 45 },
  plan: null,
  setWindow: (start, hours) => set({ window: { start, end: start + hours * 3600_000 }, cursor: start }),
  setCursor: (t) => set((s) => ({ cursor: Math.min(Math.max(t, s.window.start), s.window.end) })),
  setPlaying: (playing) => set({ playing }),
  setTimeMode: (timeMode) => set({ timeMode }),
  select: (selection) => set({ selection }),
  setOffNadir: (minOffNadir, maxOffNadir) => set({ offNadir: { minOffNadir, maxOffNadir } }),
  setPlan: (plan) => set({ plan }),
}))

/** Is this satellite visible under the current selection filter? */
export function matchesSatellite(sel: Selection, satelliteId: string): boolean {
  return sel?.kind !== 'satellite' || sel.id === satelliteId
}
