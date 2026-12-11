import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { PassTable } from '../src/components/PassTable'
import { passes } from './fixtures'
import { server } from './server'
import { renderWithClient } from './render'

describe('error state', () => {
  it('shows the error when the API returns 500, and Retry loads the data', async () => {
    let calls = 0
    server.use(http.get('/api/passes', () => {
      calls++
      return calls === 1
        ? HttpResponse.json({ error: { code: 'unavailable', message: 'orbit service: connection refused' } }, { status: 500 })
        : HttpResponse.json({ passes })
    }))
    renderWithClient(<PassTable />)

    expect(await screen.findByRole('alert')).toHaveTextContent('orbit service: connection refused')
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findAllByTestId('pass-row')).toHaveLength(3)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('shows an empty state that says what to do next', async () => {
    server.use(http.get('/api/passes', () => HttpResponse.json({ passes: [] })))
    renderWithClient(<PassTable />)
    expect(await screen.findByText('No passes match.')).toBeInTheDocument()
    expect(screen.getByText(/Add a ground station/)).toBeInTheDocument()
  })
})
