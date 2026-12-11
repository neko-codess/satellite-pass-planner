// TypeScript mirror of the REST API's JSON (see services/api/internal/adapter/httpapi/dto.go).

export interface Satellite {
  id: string
  name: string
  noradId: number
  epoch: string
  ageDays: number
  line1: string
  line2: string
}

export interface Station {
  id: string
  name: string
  lat: number
  lon: number
  altM: number
  minElevation: number
}

export interface Target {
  id: string
  name: string
  lat: number
  lon: number
}

/** [unixSeconds, lat, lon, altKm] */
export type TrackPoint = [number, number, number, number]

export interface Track {
  satelliteId: string
  points: TrackPoint[]
}

export interface Pass {
  id: string
  satelliteId: string
  stationId: string
  aos: string
  los: string
  durationSec: number
  maxElevation: number
  maxElevationTime: string
  clippedStart: boolean
  clippedEnd: boolean
}

export interface AccessWindow {
  id: string
  satelliteId: string
  targetId: string
  start: string
  end: string
  durationSec: number
  bestTime: string
  minOffNadir: number
  lookSide: 'left' | 'right'
  ascending: boolean
  clippedStart: boolean
  clippedEnd: boolean
}

export interface ImagingRequest {
  id: string
  targetId: string
  priority: number
  deadline: string
}

export interface ScheduledRequest {
  requestId: string
  targetId: string
  priority: number
  satelliteId: string
  imagingStart: string
  imagingEnd: string
  offNadir: number
  lookSide: string
  downlink: Pass
}

export interface RejectedRequest {
  requestId: string
  targetId: string
  priority: number
  reason: string
  message: string
}

export interface Plan {
  window: { start: string; end: string }
  generatedAt: string
  scheduled: ScheduledRequest[]
  rejected: RejectedRequest[]
  metrics: {
    requested: number
    scheduled: number
    byPriority: { priority: number; requested: number; scheduled: number }[]
  }
}

export interface Config {
  defaults: {
    windowHours: number
    minElevation: number
    minOffNadir: number
    maxOffNadir: number
    trackStepSeconds: number
  }
  serverTime: string
  limits: { satellites: number; stations: number; targets: number; windowHours: number }
}
