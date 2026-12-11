import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { SatelliteForm } from '../src/components/SatelliteForm'
import { satellites } from './fixtures'
import { server } from './server'
import { renderWithClient } from './render'

const iss = satellites[0]!

describe('SatelliteForm', () => {
  it('shows a validation error for a malformed TLE and does not call the API', async () => {
    const spy = vi.fn()
    server.use(http.post('/api/satellites', () => { spy(); return HttpResponse.json({}) }))
    renderWithClient(<SatelliteForm />)

    // Last digit of line 1 changed: the checksum no longer matches.
    const broken = `${iss.line1.slice(0, 68)}0\n${iss.line2}`
    await userEvent.type(screen.getByLabelText('Paste a TLE'), broken)
    await userEvent.click(screen.getByRole('button', { name: 'Add TLE' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(/checksum/i)
    expect(screen.getByLabelText('Paste a TLE')).toHaveAttribute('aria-invalid', 'true')
    expect(spy).not.toHaveBeenCalled()
  })

  it('sends a valid TLE to the API and clears the form', async () => {
    let body: unknown
    server.use(http.post('/api/satellites', async ({ request }) => {
      body = await request.json()
      return HttpResponse.json(iss, { status: 201 })
    }))
    renderWithClient(<SatelliteForm />)

    const text = `ISS (ZARYA)\n${iss.line1}\n${iss.line2}`
    await userEvent.type(screen.getByLabelText('Paste a TLE'), text)
    await userEvent.click(screen.getByRole('button', { name: 'Add TLE' }))

    await vi.waitFor(() => expect(body).toEqual({ tle: text }))
    await vi.waitFor(() => expect(screen.getByLabelText('Paste a TLE')).toHaveValue(''))
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('shows the server error message when the API rejects the TLE', async () => {
    server.use(http.post('/api/satellites', () =>
      HttpResponse.json({ error: { code: 'limit_exceeded', message: 'at most 20 satellites' } }, { status: 400 })))
    renderWithClient(<SatelliteForm />)
    await userEvent.type(screen.getByLabelText('Paste a TLE'), `${iss.line1}\n${iss.line2}`)
    await userEvent.click(screen.getByRole('button', { name: 'Add TLE' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('at most 20 satellites')
  })
})
