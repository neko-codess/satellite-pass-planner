import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import { useStore } from '../src/state/store'

/** Renders with a fresh query cache and a fixed planning window. */
export function renderWithClient(ui: ReactElement) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  const start = Date.parse('2026-12-11T00:00:00Z')
  useStore.setState({ window: { start, end: start + 48 * 3600_000 }, cursor: start })
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}
