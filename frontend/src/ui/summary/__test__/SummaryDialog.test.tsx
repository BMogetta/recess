import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { SummaryDialog } from '../SummaryDialog'

function renderDialog(props: Partial<Parameters<typeof SummaryDialog>[0]> = {}) {
  const onClose = vi.fn()
  render(
    <>
      <button type='button'>Opener</button>
      <SummaryDialog
        kicker='Round 2 complete'
        title='ada wins the round'
        reason='The deck ran out.'
        onClose={onClose}
        testId='summary'
        actions={
          <button type='button' onClick={onClose}>
            Continue
          </button>
        }
        {...props}
      >
        <p>Body</p>
      </SummaryDialog>
    </>,
  )
  return { onClose }
}

describe('SummaryDialog', () => {
  it('is a modal dialog named by kicker and title, described by the reason', () => {
    renderDialog()
    const dialog = screen.getByRole('dialog', { name: 'Round 2 complete ada wins the round' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAccessibleDescription('The deck ran out.')
  })

  it('announces the result through a polite live region', () => {
    renderDialog()
    const title = screen.getByTestId('summary-title')
    expect(title.closest('[aria-live="polite"]')).not.toBeNull()
  })

  it('announces a rating line that arrives later', () => {
    renderDialog({ rating: 'Rating 1200 → 1210 (+10)' })
    expect(screen.getByTestId('summary-rating')).toHaveAttribute('aria-live', 'polite')
  })

  it('renders the body, the rating line only when given, and the actions', () => {
    renderDialog()
    expect(screen.getByTestId('summary-body')).toHaveTextContent('Body')
    expect(screen.queryByTestId('summary-rating')).not.toBeInTheDocument()
    expect(screen.getByTestId('summary-actions')).toHaveTextContent('Continue')
  })

  it('omits the reason when there is none', () => {
    renderDialog({ reason: null })
    expect(screen.queryByTestId('summary-reason')).not.toBeInTheDocument()
    expect(screen.getByRole('dialog')).not.toHaveAttribute('aria-describedby')
  })

  it('works from the keyboard: focus starts on the headline, Tab stays inside, Escape closes', async () => {
    const { onClose } = renderDialog()
    const cont = screen.getByRole('button', { name: 'Continue' })
    // Not on an action: a key meant for the board must not trigger one.
    expect(screen.getByTestId('summary-title')).toHaveFocus()
    await userEvent.tab()
    expect(cont).toHaveFocus()
    await userEvent.tab()
    expect(cont).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('carries the tone as data only', () => {
    renderDialog({ tone: 'win' })
    expect(screen.getByRole('dialog')).toHaveAttribute('data-tone', 'win')
  })
})
