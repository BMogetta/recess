import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { rooms } from '@/features/room/api'
import { isSeated } from '@/features/room/seated'
import type { RoomView } from '@/lib/api'
import { keys } from '@/lib/queryClient'
import { useAppStore } from '@/stores/store'
import { testId } from '@/utils/testId'
import styles from './OpenRooms.module.css'
import { RoomCard } from './RoomCard'
import { RoomCardSkeleton } from './RoomCardSkeleton'

export function OpenRooms({ disabled }: { disabled?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const playerId = useAppStore(s => s.player?.id)

  // Navigating alone would open the room as a spectator, which the gateway
  // refuses for rooms without spectators. Take a seat first, like the code flow.
  const join = useMutation({
    mutationFn: (view: RoomView) =>
      playerId && isSeated(view, playerId) ? Promise.resolve(view) : rooms.join(view.room.code),
    onSuccess: view => {
      qc.invalidateQueries({ queryKey: keys.rooms() })
      navigate({ to: '/rooms/$roomId', params: { roomId: view.room.id } })
    },
  })

  const { data, isLoading } = useQuery({
    queryKey: keys.rooms(),
    queryFn: () => rooms.list(),
    refetchInterval: 10_000,
  })
  const roomList = data?.items ?? []

  return (
    <section>
      <h2 className={styles.title}>
        {t('lobby.openRooms')}
        <span className={styles.count}>{roomList.length}</span>
      </h2>

      {isLoading ? (
        <div className={styles.list}>
          <RoomCardSkeleton />
          <RoomCardSkeleton />
          <RoomCardSkeleton />
        </div>
      ) : roomList.length === 0 ? (
        <p {...testId('lobby-no-rooms')} className={styles.empty}>
          {t('lobby.noRooms')}
        </p>
      ) : (
        <div {...testId('lobby-room-list')} className={styles.list}>
          {roomList.map(view => (
            <RoomCard
              key={view.room.id}
              view={view}
              disabled={disabled || join.isPending}
              onJoin={() => join.mutate(view)}
            />
          ))}
        </div>
      )}
    </section>
  )
}
