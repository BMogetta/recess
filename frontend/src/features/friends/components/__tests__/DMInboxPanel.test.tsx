import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useAppStore } from '@/stores/store'
import { DMInboxPanel } from '../DMInboxPanel'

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

function renderPanel(initialTarget?: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <DMInboxPanel onClose={vi.fn()} initialTarget={initialTarget} />
    </QueryClientProvider>,
  )
}

describe('DMInboxPanel dialog semantics', () => {
  beforeEach(() => {
    useAppStore.setState({
      player: { id: 'p-me', username: 'me', role: 'player', is_bot: false, created_at: '' },
    })
  })

  it('exposes the inbox as a labelled modal dialog', () => {
    renderPanel()
    const dialog = screen.getByRole('dialog')
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAttribute('aria-labelledby', 'dm-inbox-title')
  })

  it('exposes an open conversation as a modal dialog named after the other player', async () => {
    renderPanel('p-ada')
    const dialog = await screen.findByRole('dialog', { name: 'ada' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveAttribute('data-testid', 'dm-conversation-panel')
  })

  it('moves focus into the conversation dialog', async () => {
    renderPanel('p-ada')
    const dialog = await screen.findByRole('dialog', { name: 'ada' })
    expect(dialog).toContainElement(document.activeElement as HTMLElement)
  })
})
