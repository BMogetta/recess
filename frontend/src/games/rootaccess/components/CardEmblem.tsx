import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { CardName } from './CardDisplay'
import styles from './CardEmblem.module.css'

interface EmblemSpec {
  /** Drawn in a 48x48 box with the shared stroke style. */
  glyph: ReactNode
}

// One stroke language for every card: 48px grid, round caps and joins,
// strokes in the accent colour, `.fill` shapes as a faint accent wash.
const EMBLEMS: Record<CardName, EmblemSpec> = {
  backdoor: {
    glyph: (
      <>
        <path d='M6 14h36M6 24h10M32 24h10M6 34h10M32 34h10M12 14v10M38 14v10M10 34v8M38 34v8' />
        <path d='M16 42V18h16v24' />
        <path className={styles.fill} d='M16 18l9 3v23l-9-2z' />
        <path d='M16 18l9 3v23l-9-2z' />
        <circle cx='22.5' cy='32' r='1' />
      </>
    ),
  },
  ping: {
    glyph: (
      <>
        <circle cx='24' cy='24' r='18' />
        <circle cx='24' cy='24' r='11' />
        <circle cx='24' cy='24' r='4' />
        <path className={styles.fill} d='M24 24L36.7 11.3A18 18 0 0 1 42 24Z' />
        <path d='M24 24L36.7 11.3' />
        <circle className={styles.dot} cx='33' cy='18' r='1.8' />
      </>
    ),
  },
  sniffer: {
    glyph: (
      <>
        <rect x='6' y='9' width='22' height='16' rx='2' />
        <path d='M10 14h8M10 19h12' />
        <circle className={styles.fill} cx='29' cy='29' r='9' />
        <circle cx='29' cy='29' r='9' />
        <path d='M25 29h8M29 25v8' />
        <path d='M35.5 35.5L42 42' />
      </>
    ),
  },
  buffer_overflow: {
    glyph: (
      <>
        <path d='M11 20v20h26V20' />
        <rect x='15' y='33' width='18' height='4' rx='1' />
        <rect x='15' y='27' width='18' height='4' rx='1' />
        <rect className={styles.fill} x='15' y='21' width='18' height='4' rx='1' />
        <rect x='17' y='12' width='18' height='4' rx='1' transform='rotate(-8 26 14)' />
        <path d='M20 9l4-4 4 4M24 5v6' />
      </>
    ),
  },
  firewall: {
    glyph: (
      <>
        <path className={styles.fill} d='M24 5l15 5v12c0 10-6.5 16-15 21C15.5 38 9 32 9 22V10z' />
        <path d='M24 5l15 5v12c0 10-6.5 16-15 21C15.5 38 9 32 9 22V10z' />
        <path d='M10 18h28M11 26h26M14 34h20M24 10v8M18 18v8M30 18v8M24 26v8' />
      </>
    ),
  },
  reboot: {
    glyph: (
      <>
        <path d='M15.5 13.5a14 14 0 1 0 17 0' />
        <path d='M24 7v15' />
        <path d='M32.5 13.5l1 -6M32.5 13.5l6 0.5' />
        <circle className={styles.fill} cx='24' cy='27' r='7' />
      </>
    ),
  },
  debugger: {
    glyph: (
      <>
        <circle className={styles.fill} cx='21' cy='21' r='14' />
        <circle cx='21' cy='21' r='14' />
        <path d='M31 31l10 10' />
        <ellipse cx='21' cy='23' rx='4.5' ry='6' />
        <path d='M21 17v12M16.5 20h-4M16.5 25h-4M25.5 20h4M25.5 25h4M18.5 15.5l-2-2.5M23.5 15.5l2-2.5' />
      </>
    ),
  },
  swap: {
    glyph: (
      <>
        <path d='M8 34c12 0 20-20 32-20' />
        <path d='M35 9l5 5-5 5' />
        <path d='M8 14c12 0 20 20 32 20' />
        <path d='M35 29l5 5-5 5' />
        <circle className={styles.dot} cx='24' cy='24' r='2' />
      </>
    ),
  },
  encrypted_key: {
    glyph: (
      <>
        <path d='M16 21v-6a8 8 0 0 1 16 0v6' />
        <rect className={styles.fill} x='10' y='21' width='28' height='21' rx='3' />
        <rect x='10' y='21' width='28' height='21' rx='3' />
        <path d='M15 27v4M19 27h2v4h-2zM25 27v4M29 27h2v4h-2zM33 27v4' />
        <circle cx='24' cy='36' r='1.8' />
      </>
    ),
  },
  root: {
    glyph: (
      <>
        <circle className={styles.fill} cx='24' cy='11' r='5' />
        <circle cx='24' cy='11' r='5' />
        <path d='M24 16v8M24 24L12 32M24 24v10M24 24l12 8' />
        <circle cx='12' cy='35' r='3' />
        <circle cx='24' cy='37' r='3' />
        <circle cx='36' cy='35' r='3' />
        <path d='M9 42h6M21 44h6M33 42h6' />
      </>
    ),
  },
}

// Accessible name of each glyph. Literal keys (not built from the card name)
// so the locale key check can see every key.
const EMBLEM_TITLE_KEYS: Record<CardName, string> = {
  backdoor: 'rootaccess.emblems.backdoor',
  ping: 'rootaccess.emblems.ping',
  sniffer: 'rootaccess.emblems.sniffer',
  buffer_overflow: 'rootaccess.emblems.buffer_overflow',
  firewall: 'rootaccess.emblems.firewall',
  reboot: 'rootaccess.emblems.reboot',
  debugger: 'rootaccess.emblems.debugger',
  swap: 'rootaccess.emblems.swap',
  encrypted_key: 'rootaccess.emblems.encrypted_key',
  root: 'rootaccess.emblems.root',
}

/** Locale key of the glyph's accessible name. @package */
export function emblemTitleKey(card: CardName): string {
  return EMBLEM_TITLE_KEYS[card]
}

/** @package */
export function CardEmblem({ card }: { card: CardName }) {
  const { t } = useTranslation()
  const title = t(EMBLEM_TITLE_KEYS[card])
  return (
    <svg className={styles.emblem} viewBox='0 0 48 48' role='img' aria-label={title}>
      <title>{title}</title>
      {EMBLEMS[card].glyph}
    </svg>
  )
}
