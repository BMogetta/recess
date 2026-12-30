import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { displayVersion, VersionBadge } from '../VersionBadge'

describe('displayVersion', () => {
  it('keeps a real version as is', () => {
    expect(displayVersion('v0.4.1-alpha.1-19-g1facad1e')).toBe('v0.4.1-alpha.1-19-g1facad1e')
  })

  it('falls back to dev when the version is missing or blank', () => {
    expect(displayVersion(undefined)).toBe('dev')
    expect(displayVersion('')).toBe('dev')
    expect(displayVersion('   ')).toBe('dev')
  })
})

describe('VersionBadge', () => {
  it('renders the version vite.config.ts injected, never "unknown" when git is available', () => {
    render(<VersionBadge />)
    const text = screen.getByTestId('version-badge').textContent ?? ''
    expect(text).not.toBe('')
    expect(text).not.toBe('unknown')
  })
})
