import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { rooms } from '@/features/room/api'
import { players } from '@/lib/api'
import type { RoomMessage, RoomPlayer } from '@/lib/schema-generated.zod'
import type { GatewaySocket, WsEvent, WsPayloadChatMessage } from '@/lib/ws'
import { useSocketStore } from '@/stores/socketStore'
import { useAppStore } from '@/stores/store'
import { defaultAvatarSpec } from '@/ui/avatar'
import { avatarDataUri } from '@/ui/avatar/renderAvatar'
import { ChatPopover } from '../ChatPopover'

const { sendMessage } = vi.hoisted(() => ({ sendMessage: vi.fn() }))
const playUiSound = vi.hoisted(() => vi.fn())
vi.mock('@/lib/sfx', async importOriginal => ({
  ...(await importOriginal<typeof import('@/lib/sfx')>()),
  playUiSound,
}))

vi.mock('@/features/room/api', () => ({
  rooms: {
    messages: vi.fn().mockResolvedValue({ items: [], total: 0 }),
    sendMessage,
  },
  mutes: { list: vi.fn().mockResolvedValue([]), mute: vi.fn(), unmute: vi.fn() },
}))

const GIF = vi.hoisted(() => ({
  id: 'g1',
  title: 'Dance',
  url: 'https://media1.giphy.com/media/g1/200w.webp',
  still_url: 'https://media1.giphy.com/media/g1/200w_s.gif',
  width: 200,
  height: 150,
}))

// GIF search never reaches a server (or GIPHY) in tests.
vi.mock('@/ui/gif/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/ui/gif/api')>()
  return {
    ...actual,
    gifs: {
      config: vi.fn().mockResolvedValue({ enabled: true }),
      search: vi.fn().mockResolvedValue({ items: [GIF] }),
    },
  }
})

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

// The WS payload carries no avatar and no null gif, unlike the REST message.
function liveMessage(overrides?: Partial<WsPayloadChatMessage>): WsPayloadChatMessage {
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

function renderChat(roomPlayers: RoomPlayer[] = []) {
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
        roomPlayers={roomPlayers}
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

  it('sends nothing for a message of spaces and invisible characters', () => {
    renderChat()
    const zeroWidthSpace = '\u200B'
    send(`   ${zeroWidthSpace}  `)
    expect(sendMessage).not.toHaveBeenCalled()
    expect(screen.getByTitle('Send')).toBeDisabled()
  })

  it('sends the trimmed text', async () => {
    sendMessage.mockResolvedValue(message())
    renderChat()
    send('  hello there  ')
    await waitFor(() => expect(sendMessage).toHaveBeenCalledWith('room-1', 'p1', 'hello there'))
  })

  it('caps the input at 500 characters', () => {
    renderChat()
    expect(screen.getByLabelText('Chat message')).toHaveAttribute('maxLength', '500')
  })

  it('plays chat_send for the sent message and no chat_receive for its echo', async () => {
    playUiSound.mockClear()
    sendMessage.mockResolvedValue(message())
    const { emit } = renderChat()

    send('hello there')

    await waitFor(() => expect(playUiSound).toHaveBeenCalledWith('chat_send'))
    emit({ type: 'chat_message', payload: liveMessage() })
    expect(playUiSound).toHaveBeenCalledTimes(1)
  })

  it('does not duplicate the message when the WS echo arrives after the POST', async () => {
    sendMessage.mockResolvedValue(message())
    const { emit } = renderChat()

    send('hello there')
    await screen.findByText('hello there')
    emit({ type: 'chat_message', payload: liveMessage() })

    expect(screen.getAllByText('hello there')).toHaveLength(1)
  })
})

describe('ChatPopover command output', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
    sendMessage.mockReset()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('keeps the /help output where it was written, before later messages', async () => {
    const { emit } = renderChat()

    send('/help')
    const help = await screen.findByText(/\/help/)
    emit({ type: 'chat_message', payload: liveMessage({ player_id: 'p2', content: 'later one' }) })
    const later = await screen.findByText('later one')

    expect(help.compareDocumentPosition(later) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })
})

describe('ChatPopover author avatars', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('renders avatars from the history and the room list without a profile request', async () => {
    const profile = vi.spyOn(players, 'profile')
    const spec = defaultAvatarSpec('custom-face')
    vi.mocked(rooms.messages).mockResolvedValueOnce({
      items: [
        message({ message_id: 'm-hist', player_id: 'p2', content: 'from history', avatar: spec }),
      ],
      total: 1,
    })
    const { emit } = renderChat([
      { id: 'p3', username: 'carol', is_bot: false, seat: 2 } as RoomPlayer,
    ])

    await screen.findByText('from history')
    expect(screen.getByTestId('avatar-p2')).toHaveAttribute('src', avatarDataUri(spec))

    // Live messages carry no avatar; the author is in the room's list without one.
    emit({
      type: 'chat_message',
      payload: liveMessage({ message_id: 'm-live', player_id: 'p3', content: 'live' }),
    })
    await screen.findByText('live')
    expect(screen.getByTestId('avatar-p3')).toHaveAttribute(
      'src',
      avatarDataUri(defaultAvatarSpec('p3')),
    )
    expect(profile).not.toHaveBeenCalled()
    profile.mockRestore()
  })
})

describe('ChatPopover resync on room subscription', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
    vi.mocked(rooms.messages).mockReset().mockResolvedValue({ items: [], total: 0 })
    useAppStore.setState({
      player: { id: 'p2', username: 'bob', role: 'user' } as never,
    })
  })

  it('refetches the history once the room subscription is confirmed', async () => {
    const { emit } = renderChat()
    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(1))

    // Sent after the first fetch but before the subscription was active, so
    // this socket never got its event; only the history has it.
    vi.mocked(rooms.messages).mockResolvedValueOnce({
      items: [message({ content: 'sent right after the join' })],
      total: 1,
    })
    emit({ type: 'room_subscribed', payload: { room_id: 'room-1', spectator: false } })

    expect(await screen.findByText('sent right after the join')).toBeInTheDocument()
    expect(rooms.messages).toHaveBeenCalledTimes(2)
  })

  it('starts a new fetch when the subscription lands during the first one', async () => {
    // The first fetch read the history before the message was saved and has
    // not answered yet; joining it would never show the message.
    let answerFirst: (v: { items: RoomMessage[]; total: number }) => void = () => {}
    vi.mocked(rooms.messages)
      .mockReturnValueOnce(
        new Promise(resolve => {
          answerFirst = resolve
        }),
      )
      .mockResolvedValueOnce({
        items: [message({ content: 'saved after the first read' })],
        total: 1,
      })
    const { emit } = renderChat()
    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(1))

    emit({ type: 'room_subscribed', payload: { room_id: 'room-1', spectator: false } })

    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(2))
    answerFirst({ items: [], total: 0 })
    expect(await screen.findByText('saved after the first read')).toBeInTheDocument()
  })

  it('does not refetch for a spectator, who cannot read the history', async () => {
    const { emit } = renderChat()
    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(1))

    emit({ type: 'room_subscribed', payload: { room_id: 'room-1', spectator: true } })

    await new Promise(r => setTimeout(r, 0))
    expect(rooms.messages).toHaveBeenCalledTimes(1)
  })

  it('ignores the subscription of another room', async () => {
    const { emit } = renderChat()
    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(1))

    emit({ type: 'room_subscribed', payload: { room_id: 'room-2', spectator: false } })

    await new Promise(r => setTimeout(r, 0))
    expect(rooms.messages).toHaveBeenCalledTimes(1)
  })

  it('keeps a live message that lands while the resync is in flight', async () => {
    const { emit } = renderChat()
    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(1))

    // The resync reads the history before the message is saved and answers
    // after the message's WS event arrived.
    let answer: (v: { items: RoomMessage[]; total: number }) => void = () => {}
    vi.mocked(rooms.messages).mockReturnValueOnce(
      new Promise(resolve => {
        answer = resolve
      }),
    )
    emit({ type: 'room_subscribed', payload: { room_id: 'room-1', spectator: false } })
    await waitFor(() => expect(rooms.messages).toHaveBeenCalledTimes(2))
    emit({ type: 'chat_message', payload: liveMessage({ content: 'live during resync' }) })
    await screen.findByText('live during resync')

    answer({ items: [], total: 0 })
    await new Promise(r => setTimeout(r, 0))

    expect(screen.getByText('live during resync')).toBeInTheDocument()
  })
})

describe('ChatPopover load earlier', () => {
  const at = (second: number) => new Date(Date.UTC(2026, 0, 1, 0, 0, second)).toISOString()

  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
    vi.mocked(rooms.messages).mockReset()
    useAppStore.setState({
      player: { id: 'p2', username: 'bob', role: 'user' } as never,
    })
  })

  it('pages back from the oldest message held and keeps the newest page', async () => {
    vi.mocked(rooms.messages)
      .mockResolvedValueOnce({
        items: [
          message({ message_id: 'm2', content: 'second', timestamp: at(2) }),
          message({ message_id: 'm3', content: 'third', timestamp: at(3) }),
        ],
        total: 3,
        has_more: true,
      })
      .mockResolvedValueOnce({
        items: [message({ message_id: 'm1', content: 'first', timestamp: at(1) })],
        total: 3,
        has_more: false,
      })
    renderChat()

    fireEvent.click(await screen.findByRole('button', { name: 'Load earlier messages' }))

    expect(await screen.findByText('first')).toBeInTheDocument()
    expect(rooms.messages).toHaveBeenLastCalledWith('room-1', { before: 'm2' })
    expect(screen.getByText('second')).toBeInTheDocument()
    expect(screen.getByText('third')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Load earlier messages' })).not.toBeInTheDocument()
  })

  it('keeps the reader at the same distance from the bottom after loading earlier', async () => {
    // jsdom has no layout: every child of an element counts as 100px of
    // height, and scrollTop is stored as set.
    const tops = new WeakMap<Element, number>()
    const height = vi
      .spyOn(HTMLElement.prototype, 'scrollHeight', 'get')
      .mockImplementation(function (this: HTMLElement) {
        return this.childElementCount * 100
      })
    const top = Object.getOwnPropertyDescriptor(Element.prototype, 'scrollTop')
    Object.defineProperty(Element.prototype, 'scrollTop', {
      configurable: true,
      get(this: Element) {
        return tops.get(this) ?? 0
      },
      set(this: Element, v: number) {
        tops.set(this, v)
      },
    })
    vi.mocked(rooms.messages)
      .mockResolvedValueOnce({
        items: [
          message({ message_id: 'm2', content: 'second', timestamp: at(2) }),
          message({ message_id: 'm3', content: 'third', timestamp: at(3) }),
        ],
        total: 3,
        has_more: true,
      })
      .mockResolvedValueOnce({
        items: [message({ message_id: 'm1', content: 'first', timestamp: at(1) })],
        total: 4,
        has_more: true,
      })
    renderChat()
    const button = await screen.findByRole('button', { name: 'Load earlier messages' })
    const list = button.parentElement as HTMLElement
    // The reader scrolled to the top of 300px of content (button + 2 lines).
    list.scrollTop = 0
    const fromBottom = list.scrollHeight - list.scrollTop

    fireEvent.click(button)
    await screen.findByText('first')

    expect(list.scrollHeight - list.scrollTop).toBe(fromBottom)
    expect(list.scrollTop).toBe(100)
    height.mockRestore()
    if (top) Object.defineProperty(Element.prototype, 'scrollTop', top)
  })

  it('offers no earlier messages when the newest page is the whole history', async () => {
    vi.mocked(rooms.messages).mockResolvedValue({
      items: [message({ content: 'only one' })],
      total: 1,
      has_more: false,
    })
    renderChat()

    await screen.findByText('only one')
    expect(screen.queryByRole('button', { name: 'Load earlier messages' })).not.toBeInTheDocument()
  })
})

describe('ChatPopover GIFs', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = vi.fn()
    sendMessage.mockReset()
    useAppStore.setState({
      player: { id: 'p1', username: 'alice', role: 'user' } as never,
    })
  })

  it('sends the chosen GIF by id and keeps the draft', async () => {
    sendMessage.mockResolvedValue(message({ message_id: 'm-gif', content: '', gif: GIF }))
    renderChat()
    const input = screen.getByLabelText('Chat message')
    fireEvent.change(input, { target: { value: 'half typed' } })

    fireEvent.click(await screen.findByRole('button', { name: 'Search GIFs' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Dance' }))

    expect(await screen.findByTestId('chat-gif-m-gif')).toBeInTheDocument()
    expect(sendMessage).toHaveBeenCalledWith('room-1', 'p1', { gif_id: 'g1' })
    expect(input).toHaveValue('half typed')
  })

  it('renders a GIF message from the GIPHY CDN instead of text', async () => {
    vi.mocked(rooms.messages).mockResolvedValueOnce({
      items: [message({ message_id: 'm-gif', player_id: 'p2', content: '', gif: GIF })],
      total: 1,
      has_more: false,
    })
    renderChat()
    const img = await screen.findByRole('img', { name: 'Dance' })
    expect(img).toHaveAttribute('src', GIF.url)
  })
})
