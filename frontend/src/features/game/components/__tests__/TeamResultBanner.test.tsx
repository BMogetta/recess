import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { TeamResultBanner } from '../TeamResultBanner'

describe('TeamResultBanner', () => {
  it('shows the team outcome and score instead of a winner', () => {
    render(
      <TeamResultBanner
        gameId='nogame'
        team={{ outcome: 'completed', score: 18, max_score: 25 }}
      />,
    )
    expect(screen.getByTestId('team-result-outcome')).toHaveTextContent('Mission complete')
    expect(screen.getByTestId('team-result-score')).toHaveTextContent('18/25')
    expect(screen.queryByTestId('team-result-rating')).not.toBeInTheDocument()
    expect(screen.getByTestId('team-result')).toHaveAttribute('data-outcome', 'completed')
  })

  it('labels a defeat', () => {
    render(
      <TeamResultBanner gameId='nogame' team={{ outcome: 'defeat', score: 0, max_score: 30 }} />,
    )
    expect(screen.getByTestId('team-result-outcome')).toHaveTextContent('Team defeat')
    expect(screen.getByTestId('team-result-score')).toHaveTextContent('0/30')
  })

  it('reads a solo run without "team"', () => {
    render(
      <TeamResultBanner
        gameId='nogame'
        team={{ outcome: 'victory', score: 42, max_score: 42 }}
        solo={true}
      />,
    )
    expect(screen.getByTestId('team-result-outcome')).toHaveTextContent('Victory')
    expect(screen.getByTestId('team-result-outcome')).not.toHaveTextContent('Team')
    expect(screen.getByRole('region', { name: 'Solo result' })).toBeInTheDocument()
  })
})
