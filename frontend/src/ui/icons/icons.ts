import type { LucideProps } from 'lucide-react'
import {
  Accessibility,
  ArrowDownUp,
  Ban,
  Bell,
  Book,
  Bot,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Clipboard,
  Clock,
  Copy,
  Crosshair,
  Dices,
  Ellipsis,
  Eye,
  Flag,
  Gamepad2,
  GripHorizontal,
  Info,
  Keyboard,
  Lock,
  Mail,
  Maximize,
  MessageSquare,
  Minus,
  MousePointer2,
  NotebookPen,
  Palette,
  Pin,
  PinOff,
  Plus,
  Send,
  Settings,
  ShieldCheck,
  SlidersHorizontal,
  Smile,
  Trash2,
  Users,
  Volume2,
  X,
} from 'lucide-react'
import type { ComponentType } from 'react'
import { GithubMark } from './GithubMark'

/**
 * Every UI icon the app uses, by name. Each Lucide icon is imported on its
 * own so the bundle only carries the icons listed here.
 *
 * @package
 */
export const ICONS = {
  accessibility: Accessibility,
  bell: Bell,
  block: Ban,
  book: Book,
  bot: Bot,
  check: Check,
  'chevron-down': ChevronDown,
  'chevron-left': ChevronLeft,
  'chevron-right': ChevronRight,
  clipboard: Clipboard,
  clock: Clock,
  close: X,
  /** The dev preview controls button (/dev/games, /dev/preview). */
  controls: SlidersHorizontal,
  copy: Copy,
  dice: Dices,
  gamepad: Gamepad2,
  /** Handle that moves a floating window (arrow keys on it move it too). */
  'drag-handle': GripHorizontal,
  eye: Eye,
  fit: Maximize,
  flag: Flag,
  github: GithubMark,
  info: Info,
  keyboard: Keyboard,
  lock: Lock,
  mail: Mail,
  message: MessageSquare,
  minus: Minus,
  more: Ellipsis,
  /** The private notepad (navbar). */
  notepad: NotebookPen,
  palette: Palette,
  /** Dock a floating window in the page's layout. */
  pin: Pin,
  plus: Plus,
  send: Send,
  settings: Settings,
  'shield-check': ShieldCheck,
  smile: Smile,
  sort: ArrowDownUp,
  /** A player that can be picked as the target of an action. */
  target: Crosshair,
  /** The operating system's own mouse cursor (Settings > Appearance). */
  'system-cursor': MousePointer2,
  trash: Trash2,
  /** Float a docked panel in its own window. */
  unpin: PinOff,
  users: Users,
  volume: Volume2,
} satisfies Record<string, ComponentType<LucideProps>>
