import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { players } from '@/lib/api'
import { i18n } from '@/lib/i18n'
import { useAppStore } from '@/stores/store'
import { defaultAvatarSpec } from '@/ui/avatar'
import { avatarDataUri } from '@/ui/avatar/renderAvatar'
import { DM_INBOX_ANCHOR_ID, DMInboxPanel } from '../DMInboxPanel'

vi.mock('@/features/friends/api', () => ({
  dmConversations: {
    list: vi
      .fn()
      .mockResolvedValue([
        { other_player_id: 'p-ada', other_username: 'ada', last_message: 'hi', unread_count: 0 },
      ]),
  },
}))

// The thread itself has its own tests; only the heading matters here.
vi.mock('../DMConversation', () => ({
  DMConversation: ({ otherUsername, titleId }: { otherUsername: string; titleId?: string }) => (
    <>
      <span id={titleId}>{otherUsername}</span>
      <input aria-label='Direct message' />
    </>
  ),
}))

function renderPanel(initialTarget?: string, onClose = vi.fn()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <button type='button' id={DM_INBOX_ANCHOR_ID}>
        Messages
      </button>
      <DMInboxPanel onClose={onClose} initialTarget={initialTarget} />
    </QueryClientProvider>,
  )
}

describe('DMInboxPanel popover semantics', () => {
  beforeEach(() => {
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  it('exposes the inbox as a labelled non-modal dialog floating over the page', () => {
    renderPanel()
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveAttribute('aria-modal', 'false')
    expect(dialog).toHaveAttribute('aria-labelledby', 'dm-inbox-title')
    expect(dialog.parentElement).toBe(document.body)
  })

  it('exposes an open conversation as a dialog named after the other player', async () => {
    renderPanel('p-ada')
    const dialog = await screen.findByRole('dialog', { name: 'ada' })
    expect(dialog).toHaveAttribute('aria-modal', 'false')
    expect(dialog).toHaveAttribute('data-testid', 'dm-conversation-panel')
  })

  it('moves focus into the conversation dialog', async () => {
    renderPanel('p-ada')
    const dialog = await screen.findByRole('dialog', { name: 'ada' })
    await waitFor(() => expect(dialog).toContainElement(document.activeElement as HTMLElement))
  })

  it('renders each conversation avatar from the list without a profile request', async () => {
    const profile = vi.spyOn(players, 'profile')
    const { dmConversations } = await import('@/features/friends/api')
    const spec = defaultAvatarSpec('custom-face')
    vi.mocked(dmConversations.list).mockResolvedValueOnce([
      {
        other_player_id: 'p-ada',
        other_username: 'ada',
        other_avatar: spec,
        last_message: 'hi',
        last_message_gif: false,
        last_message_at: '2026-01-01T00:00:00Z',
        unread_count: 0,
      },
      {
        other_player_id: 'p-lin',
        other_username: 'lin',
        last_message: 'yo',
        last_message_gif: false,
        last_message_at: '2026-01-01T00:00:00Z',
        unread_count: 0,
      },
    ])
    renderPanel()
    expect(await screen.findByTestId('avatar-p-ada')).toHaveAttribute('src', avatarDataUri(spec))
    expect(screen.getByTestId('avatar-p-lin')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p-lin')),
    )
    expect(profile).not.toHaveBeenCalled()
    profile.mockRestore()
  })

  it('closes on Escape and returns focus to the header envelope', async () => {
    const onClose = vi.fn()
    renderPanel(undefined, onClose)
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledWith('escape')
    expect(screen.getByRole('button', { name: 'Messages' })).toHaveFocus()
  })

  describe('in Spanish', () => {
    afterEach(async () => {
      await i18n.changeLanguage('en')
    })

    it('translates the title, the close button and the empty state', async () => {
      await i18n.changeLanguage('es')
      const { dmConversations } = await import('@/features/friends/api')
      vi.mocked(dmConversations.list).mockResolvedValueOnce([])
      renderPanel()
      expect(screen.getByRole('dialog', { name: 'Mensajes' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Cerrar mensajes' })).toBeInTheDocument()
      expect(await screen.findByText('Todavía no tenés conversaciones.')).toBeInTheDocument()
    })
  })
})
