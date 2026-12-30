import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { AvatarBuilder } from '../AvatarBuilder'
import { AVATAR_OPTION_VALUES, defaultAvatarSpec, parseAvatarSpec } from '../avatarSpec'

const initial = defaultAvatarSpec('builder-player')

function setup() {
  const onSave = vi.fn()
  const onClose = vi.fn()
  render(
    <AvatarBuilder playerId='builder-player' initial={initial} onSave={onSave} onClose={onClose} />,
  )
  return { onSave, onClose }
}

describe('AvatarBuilder', () => {
  it('is a labelled modal dialog', () => {
    setup()
    expect(screen.getByRole('dialog', { name: 'Edit avatar' })).toHaveAttribute(
      'aria-modal',
      'true',
    )
  })

  it('steps a part with the next button and saves the new spec', () => {
    const { onSave } = setup()
    const hair = AVATAR_OPTION_VALUES.hair
    fireEvent.click(screen.getByRole('button', { name: 'Next Hair' }))
    fireEvent.click(screen.getByTestId('avatar-builder-save'))

    const saved = onSave.mock.calls[0][0]
    expect(saved.options.hair).toBe(hair[(hair.indexOf(initial.options.hair) + 1) % hair.length])
    expect(parseAvatarSpec(saved)).not.toBeNull()
  })

  it('picks a colour from the swatches', () => {
    const { onSave } = setup()
    const target = AVATAR_OPTION_VALUES.skinColor.find(c => c !== initial.options.skinColor)!
    fireEvent.click(screen.getByTestId(`avatar-skinColor-${target}`))
    fireEvent.click(screen.getByTestId('avatar-builder-save'))
    expect(onSave.mock.calls[0][0].options.skinColor).toBe(target)
  })

  it('picks a variant from the browse popover with the keyboard', async () => {
    const user = userEvent.setup()
    const { onSave } = setup()
    await user.click(screen.getByRole('button', { name: 'Choose Nose' }))
    // Focus lands on the current choice, so keyboard users start there.
    const current = screen.getByTestId(`avatar-nose-option-${initial.options.nose}`)
    await waitFor(() => expect(current).toHaveFocus())
    const option = screen.getByTestId('avatar-nose-option-variant06')
    option.focus()
    await user.keyboard('{Enter}')
    fireEvent.click(screen.getByTestId('avatar-builder-save'))
    expect(onSave.mock.calls[0][0].options.nose).toBe('variant06')
  })

  it('randomizes to a valid spec', () => {
    const { onSave } = setup()
    fireEvent.click(screen.getByTestId('avatar-builder-randomize'))
    fireEvent.click(screen.getByTestId('avatar-builder-save'))
    expect(parseAvatarSpec(onSave.mock.calls[0][0])).not.toBeNull()
  })

  it('shows an accessory colour only while the accessory is on', () => {
    render(
      <AvatarBuilder
        playerId='builder-player'
        initial={{ ...initial, options: { ...initial.options, glasses: 'none' } }}
        onSave={vi.fn()}
        onClose={vi.fn()}
      />,
    )
    expect(screen.queryByText('Glasses color')).toBeNull()
    // "none" is first, so the next value turns glasses on.
    fireEvent.click(screen.getByRole('button', { name: 'Next Glasses' }))
    expect(screen.getByText('Glasses color')).toBeInTheDocument()
  })

  it('cancels without saving', () => {
    const { onSave, onClose } = setup()
    fireEvent.click(screen.getByTestId('avatar-builder-cancel'))
    expect(onClose).toHaveBeenCalled()
    expect(onSave).not.toHaveBeenCalled()
  })
})
