import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api'
import type { Gif } from '@/lib/schema-generated.zod'
import { GifPickerButton } from '../GifPickerButton'

const { config, search, flag } = vi.hoisted(() => ({
  config: vi.fn(),
  search: vi.fn(),
  flag: { on: true },
}))

// The API never reaches a server, let alone GIPHY.
vi.mock('../api', async importOriginal => {
  const actual = await importOriginal<typeof import('../api')>()
  return { ...actual, gifs: { config, search } }
})

vi.mock('@unleash/proxy-client-react', () => ({
  useFlag: () => flag.on,
  useFlagsStatus: () => ({ flagsReady: true }),
}))

vi.mock('@/hooks/useMotionPreference', () => ({
  useReducedMotionPreference: () => false,
}))

function gif(id: string, title = `GIF ${id}`): Gif {
  return {
    id,
    title,
    url: `https://media1.giphy.com/media/${id}/200w.webp`,
    still_url: `https://media1.giphy.com/media/${id}/200w_s.gif`,
    width: 200,
    height: 150,
  }
}

function renderPicker(onSelect = vi.fn()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <GifPickerButton onSelect={onSelect} testId='gif-btn' />
    </QueryClientProvider>,
  )
  return { onSelect }
}

beforeEach(() => {
  config.mockReset().mockResolvedValue({ enabled: true })
  search.mockReset().mockResolvedValue({ items: [gif('a1', 'Dance'), gif('b2')] })
  flag.on = true
})

describe('GifPickerButton', () => {
  it('renders nothing when the server has GIFs off', async () => {
    config.mockResolvedValue({ enabled: false })
    renderPicker()
    await waitFor(() => expect(config).toHaveBeenCalled())
    expect(screen.queryByRole('button', { name: 'Search GIFs' })).toBeNull()
  })

  it('renders nothing when the chat-gifs-enabled flag is off', async () => {
    flag.on = false
    renderPicker()
    await waitFor(() => expect(config).toHaveBeenCalled())
    expect(screen.queryByRole('button', { name: 'Search GIFs' })).toBeNull()
  })

  it('opens on trending with the GIPHY attribution and sends the chosen GIF', async () => {
    const { onSelect } = renderPicker()
    fireEvent.click(await screen.findByRole('button', { name: 'Search GIFs' }))

    expect(screen.getByText('Powered by GIPHY')).toBeTruthy()
    const pick = await screen.findByRole('button', { name: 'Dance' })
    expect(search).toHaveBeenCalledWith('', 0, 'en')
    const img = pick.querySelector('img')
    expect(img?.getAttribute('src')).toBe('https://media1.giphy.com/media/a1/200w.webp')
    expect(img?.getAttribute('referrerpolicy')).toBe('no-referrer')

    fireEvent.click(pick)
    expect(onSelect).toHaveBeenCalledWith(gif('a1', 'Dance'))
    expect(screen.queryByRole('dialog', { name: 'GIF picker' })).toBeNull()
  })

  it('searches after a pause in typing', async () => {
    renderPicker()
    fireEvent.click(await screen.findByRole('button', { name: 'Search GIFs' }))
    await screen.findByRole('button', { name: 'Dance' })
    fireEvent.change(screen.getByLabelText('Search GIPHY'), { target: { value: 'cats' } })
    await waitFor(() => expect(search).toHaveBeenCalledWith('cats', 0, 'en'), { timeout: 2000 })
    expect(search).not.toHaveBeenCalledWith('c', 0, 'en')
  })

  it('says GIF search is busy when the app-wide budget is spent, without retrying', async () => {
    search.mockRejectedValue(new ApiError(429, 'gif_search_busy'))
    renderPicker()
    fireEvent.click(await screen.findByRole('button', { name: 'Search GIFs' }))
    expect(await screen.findByText('GIF search is busy, try again later')).toBeTruthy()
    expect(search).toHaveBeenCalledTimes(1)
  })

  it('loads the next page when there is one', async () => {
    search
      .mockResolvedValueOnce({ items: [gif('a1')], next_offset: 24 })
      .mockResolvedValueOnce({ items: [gif('c3')] })
    renderPicker()
    fireEvent.click(await screen.findByRole('button', { name: 'Search GIFs' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Show more' }))
    await screen.findByRole('button', { name: 'GIF c3' })
    expect(search).toHaveBeenLastCalledWith('', 24, 'en')
    expect(screen.queryByRole('button', { name: 'Show more' })).toBeNull()
  })
})
