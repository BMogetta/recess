import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { TableNotes } from '../TableNotes'

describe('TableNotes', () => {
  it('opens and closes the panel from its toggle', async () => {
    const user = userEvent.setup()
    render(
      <TableNotes label='Details' tid='notes'>
        <p>legend</p>
      </TableNotes>,
    )
    const toggle = screen.getByRole('button', { name: 'Details' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.getByTestId('notes')).not.toBeVisible()
    await user.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByTestId('notes')).toBeVisible()
    await user.click(toggle)
    expect(screen.getByTestId('notes')).not.toBeVisible()
  })

  it('closes on Escape and on a press outside', async () => {
    const user = userEvent.setup()
    render(
      <>
        <button type='button'>elsewhere</button>
        <TableNotes label='Details' tid='notes'>
          <p>legend</p>
        </TableNotes>
      </>,
    )
    await user.click(screen.getByRole('button', { name: 'Details' }))
    await user.keyboard('{Escape}')
    expect(screen.getByTestId('notes')).not.toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Details' }))
    await user.click(screen.getByRole('button', { name: 'elsewhere' }))
    expect(screen.getByTestId('notes')).not.toBeVisible()
  })

  it('flags the toggle when something in the notes matters now', () => {
    render(
      <TableNotes label='Details' tid='notes' flagged={true}>
        <p>limit reached</p>
      </TableNotes>,
    )
    expect(screen.getByTestId('notes-toggle')).toHaveAttribute('data-flagged')
  })
})
