import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { SeatTarget, type SeatTargeting, SeatTargetingProvider } from '../SeatTarget'
import { soleTarget } from '../soleTarget'

function Table({ targeting }: { targeting: SeatTargeting | null }) {
  return (
    <SeatTargetingProvider value={targeting}>
      <SeatTarget playerId='ada'>
        <span>ada plate</span>
      </SeatTarget>
      <SeatTarget playerId='lin'>
        <span>lin plate</span>
      </SeatTarget>
      <SeatTarget playerId='moe'>
        <span>moe plate</span>
      </SeatTarget>
    </SeatTargetingProvider>
  )
}

describe('SeatTarget', () => {
  it('draws only the plate while no pick is under way', () => {
    render(<Table targeting={null} />)
    expect(screen.getByText('ada plate')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('names each seat after the action and says why a seat is blocked', async () => {
    const user = userEvent.setup()
    const onPick = vi.fn()
    render(
      <Table
        targeting={{
          seats: {
            ada: { available: true, label: 'Sniff ada' },
            lin: { available: false, reason: 'protected', label: 'lin: protected' },
          },
          selected: 'ada',
          onPick,
        }}
      />,
    )
    const ada = screen.getByRole('button', { name: 'Sniff ada' })
    expect(ada).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'lin: protected' })).toBeDisabled()
    // A seat left out of the pick gets no layer at all.
    expect(screen.queryByTestId('seat-target-moe')).not.toBeInTheDocument()
    await user.click(ada)
    expect(onPick).toHaveBeenCalledWith('ada')
  })

  it('reaches every open seat with Tab', async () => {
    const user = userEvent.setup()
    render(
      <Table
        targeting={{
          seats: {
            ada: { available: true, label: 'Pass to ada' },
            lin: { available: true, label: 'Pass to lin', hint: 'win' },
          },
          selected: null,
          onPick: () => {},
        }}
      />,
    )
    await user.tab()
    expect(screen.getByRole('button', { name: 'Pass to ada' })).toHaveFocus()
    await user.tab()
    expect(screen.getByRole('button', { name: 'Pass to lin' })).toHaveFocus()
  })

  it('opens a follow-up beside the selected seat', () => {
    render(
      <Table
        targeting={{
          seats: { ada: { available: true, label: 'Ping ada' } },
          selected: 'ada',
          onPick: () => {},
          followUp: { label: "Guess ada's card", content: <p>cards</p>, onClose: () => {} },
        }}
      />,
    )
    expect(screen.getByRole('dialog', { name: "Guess ada's card" })).toHaveTextContent('cards')
  })
})

describe('soleTarget', () => {
  it('is the only open seat, else nothing', () => {
    const open = { available: true as const, label: '' }
    const blocked = { available: false as const, reason: 'out' as const, label: '' }
    expect(soleTarget({ a: open, b: blocked })).toBe('a')
    expect(soleTarget({ a: open, b: open })).toBeNull()
    expect(soleTarget({ b: blocked })).toBeNull()
  })
})
