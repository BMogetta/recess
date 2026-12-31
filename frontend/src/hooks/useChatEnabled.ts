import { useFlag, useFlagsStatus } from '@unleash/proxy-client-react'
import { Flags } from '@/lib/flags'

/**
 * Whether chat inputs (room chat and direct messages) take messages, or show
 * the paused notice because the `chat-enabled` flag is off.
 *
 * Default-on: before the first Unleash fetch it answers true, so the input
 * never flashes a paused notice on load. Under maintenance it also answers
 * true: the global banner already explains why sends fail, so a second
 * notice would only repeat it.
 */
export function useChatEnabled(): boolean {
  const { flagsReady } = useFlagsStatus()
  const chatFlag = useFlag(Flags.ChatEnabled)
  const maintenanceOn = useFlag(Flags.MaintenanceMode)
  return !flagsReady || chatFlag || maintenanceOn
}
