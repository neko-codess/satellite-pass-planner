import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PassTable } from '../src/components/PassTable'
import { useStore } from '../src/state/store'
import { renderWithClient } from './render'

const rowText = () => screen.getAllByTestId('pass-row').map((r) => within(r).getAllByRole('cell').slice(0, 3).map((c) => c.textContent).join(' | '))

describe('PassTable', () => {
  it('shows passes sorted by AOS, and reverses on a second click', async () => {
    renderWithClient(<PassTable />)
    expect(await screen.findAllByTestId('pass-row')).toHaveLength(3)

    // Default: ascending AOS. The ISS/Tokyo pass (03:37) comes first.
    expect(rowText()[0]).toContain('ISS (ZARYA) | Tokyo | 2026-12-11 03:37:04Z')
    expect(screen.getByRole('columnheader', { name: /AOS/ })).toHaveAttribute('aria-sort', 'ascending')

    await userEvent.click(screen.getByRole('button', { name: /AOS/ }))
    expect(screen.getByRole('columnheader', { name: /AOS/ })).toHaveAttribute('aria-sort', 'descending')
    expect(rowText()[0]).toContain('Svalbard | 2026-12-11 05:04:00Z')
  })

  it('filters by station', async () => {
    renderWithClient(<PassTable />)
    await screen.findAllByTestId('pass-row')

    await userEvent.selectOptions(screen.getByLabelText('Filter by station'), 'svalbard')
    const rows = screen.getAllByTestId('pass-row')
    expect(rows).toHaveLength(2)
    rows.forEach((r) => expect(r).toHaveTextContent('Svalbard'))
    expect(screen.getByText('2 passes')).toBeInTheDocument()
  })

  it('selects a pass with the keyboard and shares it through the store', async () => {
    renderWithClient(<PassTable />)
    const [first] = await screen.findAllByTestId('pass-row')
    first!.focus()
    await userEvent.keyboard('{Enter}')
    expect(first).toHaveAttribute('aria-selected', 'true')
    expect(useStore.getState().selection).toMatchObject({ kind: 'pass', satelliteId: '25544' })
  })
})
