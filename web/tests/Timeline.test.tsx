import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { Timeline } from '../src/components/Timeline'
import { useStore } from '../src/state/store'
import { access, passes } from './fixtures'
import { renderWithClient } from './render'

describe('Timeline', () => {
  it('renders one bar per pass and access window, and marks overlapping passes at a station as conflicts', async () => {
    renderWithClient(<Timeline />)
    const bars = await screen.findAllByTestId('timeline-bar')
    expect(bars).toHaveLength(passes.length + access.length)

    // The two Svalbard passes overlap (05:00-05:10 and 05:04-05:12): both are conflicts.
    const conflicts = bars.filter((b) => b.getAttribute('data-conflict') === 'true')
    expect(conflicts).toHaveLength(2)
    conflicts.forEach((b) => expect(b.getAttribute('aria-label')).toMatch(/Svalbard[\s\S]*CONFLICT/))
    expect(screen.getByText('2 conflicting passes')).toBeInTheDocument()

    // The Tokyo pass is alone: no conflict.
    const tokyo = bars.find((b) => b.getAttribute('aria-label')?.includes('over Tokyo'))
    expect(tokyo).toHaveAttribute('data-conflict', 'false')
  })

  it('selects a pass when its bar is clicked', async () => {
    renderWithClient(<Timeline />)
    const bars = await screen.findAllByTestId('timeline-bar')
    const tokyo = bars.find((b) => b.getAttribute('aria-label')?.includes('over Tokyo'))!
    // fireEvent: jsdom's synthetic mousedown has no `view`, which d3-zoom's
    // drag handling needs; a real browser always sets it.
    fireEvent.click(tokyo)
    expect(useStore.getState().selection).toMatchObject({ kind: 'pass', id: passes[1]!.id })
  })

  it('hides other satellites when one satellite is selected', async () => {
    renderWithClient(<Timeline />)
    await screen.findAllByTestId('timeline-bar')
    act(() => useStore.getState().select({ kind: 'satellite', id: '25544' }))
    await waitFor(() => expect(screen.getAllByTestId('timeline-bar')).toHaveLength(2)) // ISS passes only
  })
})
