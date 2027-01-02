import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { BuildDiagram } from '../BuildDiagram'
import { ClueChips } from '../ClueChips'
import { COPIES_PER_VALUE, moduleRecord, SYSTEM_ART, SYSTEM_SIZE } from '../cardData'
import { HazardPlacard } from '../HazardPlacard'
import { ModuleKnowledge } from '../ModuleCard'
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

  it('draws only the values still possible and letters each chip', () => {
    const { container } = render(
      <ClueChips caption='Clues' chips={[{ letter: 'R', tint: 'red' }]} possible={[2, 3]} />,
    )
    const values = [...container.querySelectorAll('text')].map(n => n.textContent)
    expect(values).toEqual(expect.arrayContaining(['R', '2', '3']))
    expect(values).not.toContain('1')
    expect(values).not.toContain('4')
    expect(values).not.toContain('5')
    expect(container.querySelector('path')).toBeNull()
  })

  it('leaves out a row whose answer is known', () => {
    const { container } = render(<ClueChips caption='Clues' chips={null} possible={null} />)
    expect(container.querySelector('rect')).toBeNull()
    expect([...container.querySelectorAll('text')].map(n => n.textContent)).toEqual(['Clues'])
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

  const sealedFace = (knowledge: React.ComponentProps<typeof ModuleFace>['knowledge']) =>
    render(<ModuleFace color='' value={0} knowledge={knowledge} />).container.querySelector(
      '[data-card-face]',
    ) as HTMLElement

  it('seals a card nothing is known about and lists what the clues allow', () => {
    const face = sealedFace({
      colors: ['RED', 'BLUE'],
      values: [2, 3],
      color_clues: ['RED'],
      value_clue: 0,
      touched: true,
    })
    expect(face.dataset.system).toBe('hidden')
    expect(face).toHaveAttribute('data-touched')
    expect(face.querySelector('[data-shape="sealed"]')?.textContent).toBe('Sealed?')
    expect(face).toHaveTextContent('Faces away')
    expect(face).toHaveTextContent('R')
    expect(face).toHaveTextContent('2')
    expect(face).toHaveTextContent('3')
    expect(face).not.toHaveTextContent('1')
  })

  it('drops the values row once the value is named', () => {
    const face = sealedFace({
      colors: ['RED', 'BLUE'],
      values: [4],
      color_clues: [],
      value_clue: 4,
      touched: true,
    })
    expect(face.dataset.system).toBe('hidden')
    expect(face.querySelector('[data-shape="sealed"]')?.textContent).toBe('Sealed4')
    expect(face).not.toHaveTextContent('1')
    expect(face).not.toHaveTextContent('5')
  })

  it('colours a card whose system is known instead of showing chips', () => {
    const face = sealedFace({
      colors: ['RED'],
      values: [1, 2, 3],
      color_clues: ['RED'],
      value_clue: 0,
      touched: true,
    })
    expect(face.dataset.system).toBe('RED')
    expect(face.querySelector('[data-shape="diamond"]')).not.toBeNull()
    expect(face).toHaveTextContent('SYS-R')
    expect(face).toHaveTextContent('Red cable')
    expect(face).toHaveTextContent('MOD-??')
  })

  it('reveals the whole face once colour and value are both known', () => {
    const face = sealedFace({
      colors: ['RED'],
      values: [4],
      color_clues: ['RED'],
      value_clue: 4,
      touched: true,
    })
    expect(face.dataset.system).toBe('RED')
    expect(face).toHaveTextContent('MOD-04')
    expect(face).not.toHaveTextContent('Faces away')
  })
})

describe('ModuleKnowledge', () => {
  const colors = ['RED', 'BLUE', 'GREEN']
  const render_ = (knowledge: Parameters<typeof ModuleKnowledge>[0]['knowledge']) =>
    render(<ModuleKnowledge knowledge={knowledge} colors={colors} />).container

  it('lists only the colors and values still possible', () => {
    const c = render_({
      colors: ['RED', 'GREEN'],
      values: [2, 5],
      color_clues: [],
      value_clue: 0,
      touched: false,
    })
    expect(c.querySelectorAll('[data-color]')).toHaveLength(2)
    expect(c.querySelector('[data-color="BLUE"]')).toBeNull()
    expect(c.textContent).toBe('25')
  })

  it('leaves out the row whose answer is known', () => {
    const c = render_({
      colors: ['RED'],
      values: [2, 5],
      color_clues: ['RED'],
      value_clue: 0,
      touched: true,
    })
    expect(c.querySelector('[data-color]')).toBeNull()
    expect(c.textContent).toBe('25')
    const d = render_({
      colors: ['RED', 'BLUE'],
      values: [4],
      color_clues: [],
      value_clue: 4,
      touched: true,
    })
    expect(d.querySelectorAll('[data-color]')).toHaveLength(2)
    expect(d.textContent).toBe('')
  })

  it('renders nothing once both are known', () => {
    const c = render_({
      colors: ['RED'],
      values: [4],
      color_clues: ['RED'],
      value_clue: 4,
      touched: true,
    })
    expect(c.firstChild).toBeNull()
  })
})
