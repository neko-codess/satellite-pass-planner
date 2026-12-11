import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { server } from './server'
import { useStore } from '../src/state/store'

const initialStore = useStore.getState()

beforeAll(() => {
  server.listen({ onUnhandledRequest: 'error' })
  // Node's fetch rejects relative URLs like "/api/passes"; a browser
  // resolves them against the page. Do the same here (after MSW patches fetch).
  const patched = globalThis.fetch
  globalThis.fetch = (input: RequestInfo | URL, init?: RequestInit) =>
    patched(typeof input === 'string' && input.startsWith('/') ? new URL(input, location.origin).toString() : input, init)
})
afterEach(() => {
  cleanup()
  server.resetHandlers()
  useStore.setState(initialStore, true)
})
afterAll(() => server.close())

// jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver
