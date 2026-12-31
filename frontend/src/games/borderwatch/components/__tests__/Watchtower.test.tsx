import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { PostView } from '../postView'
import { type PostCapture, Watchtower } from '../Watchtower'
import styles from '../Watchtower.module.css'

const BASE: PostView = {
  n: 4,
  control: 'contested',
  claim: null,
  occupied: false,
  blizzard: false,
  trench: false,
}

function draw(over: Partial<PostView>, capture?: PostCapture) {
  const { container } = render(<Watchtower view={{ ...BASE, ...over }} capture={capture} />)
  const svg = container.querySelector('svg')
  if (!svg) throw new Error('no drawing')
  const part = (cls: string) => svg.querySelector(`.${cls}`)
  return {
    svg,
    tower: part(styles.tower),
    flag: part(styles.flag),
    portcullis: part(styles.portcullis),
    swords: part(styles.fight),
    moat: part(styles.moat),
    snow: part(styles.snow),
    chevrons: svg.querySelector('[data-side]'),
    badges: [...svg.querySelectorAll('[data-mark]')].map(b => b.getAttribute('data-mark')),
    numeral: svg.querySelector('text')?.textContent,
    ring: svg.querySelector('[data-capture-ring]'),
  }
}

describe('Watchtower', () => {
  it('is hidden from assistive tech and shows the post number', () => {
    const d = draw({})
    expect(d.svg).toHaveAttribute('aria-hidden', 'true')
    expect(d.numeral).toBe('4')
  })

  it('draws an empty contested post as a ruin with no flag', () => {
    const d = draw({})
    expect(d.svg).toHaveAttribute('data-control', 'contested')
    expect(d.tower).toHaveAttribute('data-ruin', 'true')
    expect(d.flag).toBeNull()
    expect(d.swords).toBeNull()
  })

  it('draws a fought-over post as a bare keep with crossed swords', () => {
    const d = draw({ occupied: true })
    expect(d.svg).toHaveAttribute('data-occupied', 'true')
    expect(d.tower).not.toHaveAttribute('data-ruin')
    expect(d.swords).not.toBeNull()
    expect(d.flag).toBeNull()
  })

  it('outlines your pennant and points the chevrons down when you can claim', () => {
    const d = draw({ occupied: true, claim: 'self' })
    expect(d.svg).toHaveAttribute('data-claim', 'self')
    expect(d.flag).toHaveAttribute('data-flag', 'self')
    expect(d.chevrons).toHaveAttribute('data-side', 'self')
    expect(d.swords).toBeNull()
  })

  it("outlines the opponent's banner and points the chevrons up when they can claim", () => {
    const d = draw({ occupied: true, claim: 'opp' })
    expect(d.svg).toHaveAttribute('data-claim', 'opp')
    expect(d.flag).toHaveAttribute('data-flag', 'opp')
    expect(d.chevrons).toHaveAttribute('data-side', 'opp')
  })

  it('flies your pennant with the portcullis down once you secure it', () => {
    const d = draw({ occupied: true, control: 'self' })
    expect(d.svg).toHaveAttribute('data-control', 'self')
    expect(d.svg).not.toHaveAttribute('data-claim')
    expect(d.flag).toHaveAttribute('data-flag', 'self')
    expect(d.portcullis).not.toBeNull()
    expect(d.chevrons).toBeNull()
  })

  it("flies the opponent's banner over hatched walls once they secure it", () => {
    const d = draw({ occupied: true, control: 'opp' })
    expect(d.svg).toHaveAttribute('data-control', 'opp')
    expect(d.flag).toHaveAttribute('data-flag', 'opp')
    expect(d.portcullis).toBeNull()
    // Hatching is a pattern the drawing defines and points the walls at.
    const pattern = d.svg.querySelector('pattern')
    expect(pattern).not.toBeNull()
    expect((d.svg as SVGSVGElement).style.getPropertyValue('--post-hatch')).toBe(
      `url(#${pattern?.id})`,
    )
    // The numeral sits on a plate, off the hatching.
    expect(d.svg.querySelector('circle')).not.toBeNull()
  })

  it('adds the snowflake badge and snowcaps under a Blizzard', () => {
    const d = draw({ occupied: true, blizzard: true })
    expect(d.svg).toHaveAttribute('data-blizzard', 'true')
    expect(d.badges).toEqual(['snowflake'])
    expect(d.snow).not.toBeNull()
    expect(d.moat).toBeNull()
  })

  it('adds the ditch badge and a moat in a Trench', () => {
    const d = draw({ occupied: true, trench: true, control: 'opp' })
    expect(d.svg).toHaveAttribute('data-trench', 'true')
    expect(d.badges).toEqual(['trench'])
    expect(d.moat).not.toBeNull()
  })

  it('gives each drawing its own hatch id', () => {
    const { container } = render(
      <>
        <Watchtower view={{ ...BASE, control: 'opp' }} />
        <Watchtower view={{ ...BASE, control: 'opp' }} />
      </>,
    )
    const ids = [...container.querySelectorAll('pattern')].map(p => p.id)
    expect(new Set(ids).size).toBe(2)
  })

  it('is at rest without a capture', () => {
    const d = draw({ occupied: true, control: 'self' })
    expect(d.svg).not.toHaveAttribute('data-capture')
    expect(d.ring).toBeNull()
  })

  it('plays the capture of a secured post with its flag, portcullis and ring', () => {
    const d = draw({ occupied: true, control: 'self' }, 7)
    expect(d.svg).toHaveAttribute('data-capture', 'playing')
    expect(d.flag).toHaveAttribute('data-flag', 'self')
    expect(d.portcullis).not.toBeNull()
    expect(d.ring).not.toBeNull()
  })

  it("plays the opponent's capture with their banner", () => {
    const d = draw({ occupied: true, control: 'opp' }, 3)
    expect(d.svg).toHaveAttribute('data-capture', 'playing')
    expect(d.flag).toHaveAttribute('data-flag', 'opp')
    expect(d.ring).not.toBeNull()
  })

  it('holds a queued capture as pending, with no ring yet', () => {
    const d = draw({ occupied: true, control: 'opp' }, 'pending')
    expect(d.svg).toHaveAttribute('data-capture', 'pending')
    expect(d.ring).toBeNull()
  })

  it('never plays a capture on a contested post', () => {
    const d = draw({ occupied: true }, 2)
    expect(d.svg).not.toHaveAttribute('data-capture')
    expect(d.ring).toBeNull()
  })

  it('never hides the claim flag of a contested post', () => {
    const d = draw({ occupied: true, claim: 'self' }, 'pending')
    expect(d.svg).not.toHaveAttribute('data-capture')
    expect(d.flag).toHaveAttribute('data-flag', 'self')
  })
})
