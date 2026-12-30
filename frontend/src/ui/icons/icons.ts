import type { LucideProps } from 'lucide-react'
import {
  Accessibility,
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
  Dices,
  Eye,
  Flag,
  Info,
  Lock,
  Mail,
  Maximize,
  MessageSquare,
  Minus,
  Palette,
  Plus,
  Send,
  Settings,
  ShieldCheck,
  Smile,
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
  book: Book,
  bot: Bot,
  check: Check,
  'chevron-down': ChevronDown,
  'chevron-left': ChevronLeft,
  'chevron-right': ChevronRight,
  clipboard: Clipboard,
  clock: Clock,
  close: X,
  copy: Copy,
  dice: Dices,
  eye: Eye,
  fit: Maximize,
  flag: Flag,
  github: GithubMark,
  info: Info,
  lock: Lock,
  mail: Mail,
  message: MessageSquare,
  minus: Minus,
  palette: Palette,
  plus: Plus,
  send: Send,
  settings: Settings,
  'shield-check': ShieldCheck,
  smile: Smile,
  users: Users,
  volume: Volume2,
} satisfies Record<string, ComponentType<LucideProps>>
