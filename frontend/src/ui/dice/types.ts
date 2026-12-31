export type DieSides = 4 | 6 | 8 | 10 | 12 | 20
export type CoinFace = 'heads' | 'tails'
export type DiceSize = 'sm' | 'md' | 'lg'

export interface DieProps {
  sides: DieSides
  /** Final value from the server. `null` means rolling with the result still on its way. */
  value: number | null
  /** Change it to roll again, even when the value repeats. */
  rollKey?: string | number
  onSettled?: (value: number) => void
  size?: DiceSize
  /** Announce the result through a live region (the tray turns this off and announces once). */
  announce?: boolean
  /** Extra delay before the toss, used by the tray to stagger dice. */
  delayMs?: number
  /** Scales how far the die is thrown from; compact trays use a short toss. */
  tossScale?: number
}

export interface CoinProps {
  result: CoinFace | null
  rollKey?: string | number
  onSettled?: (result: CoinFace) => void
  size?: DiceSize
  announce?: boolean
  delayMs?: number
  tossScale?: number
}

export type TrayItem =
  | { id: string; kind: 'die'; sides: DieSides; value: number | null }
  | { id: string; kind: 'coin'; result: CoinFace | null }

export interface DiceTrayProps {
  items: TrayItem[]
  rollKey?: string | number
  /** Delay between consecutive dice leaving the hand. */
  staggerMs?: number
  size?: DiceSize
  onSettled?: (items: TrayItem[]) => void
  label?: string
  /**
   * Play the dice throw sound when a roll starts (default true). A game that
   * sounds its rolls through its own sound map turns it off.
   */
  sound?: boolean
}
