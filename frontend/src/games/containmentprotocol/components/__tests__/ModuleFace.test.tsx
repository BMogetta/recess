import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { BuildDiagram } from '../BuildDiagram'
import { ClueChips } from '../ClueChips'
import { COPIES_PER_VALUE, moduleRecord, SYSTEM_ART, SYSTEM_SIZE } from '../cardData'
import { HazardPlacard } from '../HazardPlacard'
import { ModuleFace } from '../ModuleFace'
import { PLACARDS } from '../placards'
import type { CableColor } from '../types'

const SYSTEMS = Object.keys(SYSTEM_ART) as CableColor[]

describe('Containment Protocol card data', () => {
  it('gives each system a placard shape and band pattern of its own', () => {
    const arts = SYSTEMS.map(c => SYSTEM_ART[c])
    expect(new Set(arts.map(a => a.shape)).size).toBe(SYSTEMS.length)
    expect(new Set(arts.map(a => a.band)).size).toBe(SYSTEMS.length)
    for (const a of arts) expect(PLACARDS[a.shape].outer).toMatch(/^M/)
  })

  it('counts 10 cards per system, 3/2/2/2/1', () => {
    expect(Object.values(COPIES_PER_VALUE).reduce((a, b) => a + b, 0)).toBe(SYSTEM_SIZE)
    expect(moduleRecord('BLUE', 5)).toMatchObject({ letter: 'B', copies: 1 })
    expect(moduleRecord('MULTI', 1)).toMatchObject({ letter: 'M', copies: 3 })
  })
})

describe('Containment Protocol primitives', () => {
  it('fills the build diagram up to the value', () => {
    const { container } = render(<BuildDiagram value={3} />)
    expect(container.querySelectorAll('[data-built="true"]')).toHaveLength(3)
    expect(container.querySelectorAll('[data-built="false"]')).toHaveLength(2)
  })

  it('draws the placard shape with its label and value', () => {
    const { container } = render(<HazardPlacard shape='hexagon' label='G' value='4' />)
    expect(container.querySelector('[data-shape="hexagon"]')).not.toBeNull()
    expect(container.textContent).toBe('G4')
  })

  it('strikes out the values clues ruled out and letters each chip', () => {
    const { container } = render(
      <ClueChips caption='Clues' chips={[{ letter: 'R', tint: 'red' }]} possible={[2, 3]} />,
    )
    expect(container.querySelectorAll('[data-possible="false"]')).toHaveLength(3)
    expect(container.textContent).toContain('R')
  })
})

describe('ModuleFace', () => {
  it('shows a face-up card by system art and value', () => {
    const { container } = render(<ModuleFace color='RED' value={3} />)
    const face = container.querySelector('[data-card-face]') as HTMLElement
    expect(face.dataset.system).toBe('RED')
    expect(face.querySelector('[data-shape="diamond"]')).not.toBeNull()
    expect(face.querySelector('[data-pattern="hazard"]')).not.toBeNull()
    expect(face).toHaveTextContent('SYS-R')
    expect(face).toHaveTextContent('Red cable')
    expect(face).toHaveTextContent('MOD-03')
    expect(face).toHaveTextContent('2 of 10')
  })

  it('seals a hidden card and shows its clues', () => {
    const { container } = render(
      <ModuleFace
        color=''
        value={0}
        knowledge={{
          colors: ['RED'],
          values: [4],
          color_clues: ['RED'],
          value_clue: 4,
          touched: true,
        }}
      />,
    )
    const face = container.querySelector('[data-card-face]') as HTMLElement
    expect(face.dataset.system).toBe('hidden')
    expect(face).toHaveAttribute('data-touched')
    expect(face.querySelector('[data-shape="sealed"]')?.textContent).toBe('Sealed4')
    expect(face).toHaveTextContent('Faces away')
  })
})
