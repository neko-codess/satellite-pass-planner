import { http, HttpResponse } from 'msw'
import { setupServer } from 'msw/node'
import { access, passes, satellites, stations, targets } from './fixtures'

// MSW intercepts fetch at the network level, so components use their
// real API code and we control the responses (including errors).
export const handlers = [
  http.get('/api/satellites', () => HttpResponse.json(satellites)),
  http.get('/api/stations', () => HttpResponse.json(stations)),
  http.get('/api/targets', () => HttpResponse.json(targets)),
  http.get('/api/requests', () => HttpResponse.json([])),
  http.get('/api/passes', () => HttpResponse.json({ passes })),
  http.get('/api/access', () => HttpResponse.json({ windows: access })),
  http.get('/api/tracks', () => HttpResponse.json({ tracks: [] })),
]

export const server = setupServer(...handlers)
