// Stable empty arrays. `data ?? []` creates a NEW array on every render,
// which makes useMemo recompute every time; these never change.
import type { Satellite, Station, Target } from '../api/types'
export const NO_SATELLITES: Satellite[] = []
export const NO_STATIONS: Station[] = []
export const NO_TARGETS: Target[] = []
