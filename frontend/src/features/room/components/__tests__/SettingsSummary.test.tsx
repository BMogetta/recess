import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { LobbySetting } from '@/lib/schema-generated.zod'
import { SettingsSummary } from '../SettingsSummary'

const descriptors: LobbySetting[] = [
  {
    key: 'turn_timeout',
    label: 'Turn timer',
    type: 'select',
    default: '60',
    options: [
      { value: '30', label: '30s' },
      { value: '60', label: '60s' },
    ],
  },
  { key: 'tokens_to_win', label: 'Tokens to win', type: 'int', default: '7' },
]

describe('SettingsSummary', () => {
  it('renders nothing without settings', () => {
    const { container } = render(<SettingsSummary descriptors={[]} values={{}} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows option labels for selects and raw values for numbers', () => {
    render(<SettingsSummary descriptors={descriptors} values={{ turn_timeout: '30' }} />)
    expect(screen.getByTestId('settings-summary-turn_timeout')).toHaveTextContent('30s')
    // Falls back to the default when the room has no value yet.
    expect(screen.getByTestId('settings-summary-tokens_to_win')).toHaveTextContent('7')
    expect(screen.getByRole('region', { name: 'Game Settings' })).toBeInTheDocument()
  })
})
