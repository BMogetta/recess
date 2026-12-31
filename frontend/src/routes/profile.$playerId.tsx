import { createFileRoute } from '@tanstack/react-router'
import { requireAuth } from '@/lib/authGuards'
import { Profile } from '../features/profile/Profile'

export const Route = createFileRoute('/profile/$playerId')({
  beforeLoad: requireAuth,
  component: () => {
    const { playerId } = Route.useParams()
    // Keyed by player: page state (an open dialog, the match page) belongs
    // to one profile and must not carry over to the next.
    return <Profile key={playerId} playerId={playerId} />
  },
})
