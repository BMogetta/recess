import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { RoomMessage } from '@/lib/schema-generated.zod'
import type { GatewaySocket, WsEvent } from '@/lib/ws'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { ChatPopover } from '../ChatPopover'

const { sendMessage } = vi.hoisted(() => ({ sendMessage: vi.fn() }))

vi.mock('@/features/room/api', () => ({
  rooms: {
    messages: vi.fn().mockResolvedValue({ items: [], total: 0 }),
    sendMessage,
  },
  mutes: { list: vi.fn().mockResolvedValue([]), mute: vi.fn(), unmute: vi.fn() },
}))

vi.mock('@unleash/proxy-client-react', () => ({
  useFlag: () => true,
  useFlagsStatus: () => ({ flagsReady: true }),
}))

vi.mock('@/ui/Toast', () => ({
  useToast: () => ({ showError: vi.fn() }),
}))

type Listener = (event: WsEvent) => void

function message(overrides?: Partial<RoomMessage>): RoomMessage {
  return {
    message_id: 'msg-1',
    room_id: 'room-1',
    player_id: 'p1',
    content: 'hello there',
    reported: false,
    hidden: false,
    timestamp: new Date().toISOString(),
    ...overrides,
  }
}

function renderChat() {
  const listeners = new Set<Listener>()
  const gw = {
    on: (fn: Listener) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
  }
  useSocketStore.setState({ gateway: gw as unknown as GatewaySocket })
  const emit = (event: WsEvent) => {
    for (const fn of listeners) fn(event)
  }

  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <ChatPopover
        roomId='room-1'
        mutedIds={new Set()}
        muteAll={false}
        onMute={() => {}}
        onUnmute={() => {}}
        onMuteAll={() => {}}
        onUnmuteAll={() => {}}
        roomPlayers={[]}
      />
    </QueryClientProvider>,
  )
  return { emit }
}

function send(text: string) {
  const input = screen.getByLabelText('Chat message')
  fireEvent.change(input, { target: { value: text } })
  fireEvent.keyDown(input, { key: 'Enter' })
}

describe('ChatPopover own messages', () => {
  beforeEach(() => {
    // jsdom does not implement scrollIntoView.
    Element.prototype.scrollIntoView = vi.fn()
    sendMessage.mockReset()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('shows the sent message from the POST response without waiting for the WS echo', async () => {
    sendMessage.mockResolvedValue(message())
    renderChat()

    send('hello there')

    expect(await screen.findByText('hello there')).toBeInTheDocument()
  })

  it('does not duplicate the message when the WS echo arrives after the POST', async () => {
    sendMessage.mockResolvedValue(message())
    const { emit } = renderChat()

    send('hello there')
    await screen.findByText('hello there')
    emit({ type: 'chat_message', payload: message() })

    expect(screen.getAllByText('hello there')).toHaveLength(1)
  })
})
