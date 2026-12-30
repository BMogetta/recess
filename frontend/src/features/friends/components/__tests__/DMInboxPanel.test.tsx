import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useAppStore } from '@/stores/store'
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

  it('closes on Escape and returns focus to the header envelope', async () => {
    const onClose = vi.fn()
    renderPanel(undefined, onClose)
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledWith('escape')
    expect(screen.getByRole('button', { name: 'Messages' })).toHaveFocus()
  })
})
