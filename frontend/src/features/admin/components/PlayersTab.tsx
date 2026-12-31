import { useEffect, useState } from 'react'
import { admin } from '@/features/admin/api'
import { PlayerRole } from '@/lib/api'
import type { Player } from '@/lib/schema-generated.zod'
import { Avatar } from '@/ui/avatar'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Admin.module.css'
import { ReasonDialog } from './ReasonDialog'

const ROLES = Object.values(PlayerRole)

interface Props {
  callerRole: string
  callerID: string
}

export function PlayersTab({ callerRole, callerID }: Props) {
  const toast = useToast()
  const [players, setPlayers] = useState<Player[]>([])
  const [loading, setLoading] = useState(true)
  // Role change waiting for its reason.
  const [pendingChange, setPendingChange] = useState<{ player: Player; role: PlayerRole } | null>(
    null,
  )
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    admin
      .listPlayers()
      .then(setPlayers)
      .catch(e => toast.showError(catchToAppError(e)))
      .finally(() => setLoading(false))
  }, [toast.showError])

  async function handleRoleChange(playerID: string, role: PlayerRole, reason: string) {
    setSaving(true)
    try {
      await admin.setRole(playerID, role, reason)
      setPlayers(prev => prev.map(p => (p.id === playerID ? { ...p, role } : p)))
      setPendingChange(null)
    } catch (e) {
      toast.showError(catchToAppError(e))
    } finally {
      setSaving(false)
    }
  }

  const canChangeRole = callerRole === PlayerRole.Owner

  return (
    <div className={styles.panel} {...testId('players-panel')}>
      {pendingChange && (
        <ReasonDialog
          title='Change role'
          description={`${pendingChange.player.username}: ${pendingChange.player.role} to ${pendingChange.role}. They are signed out everywhere and sign in again with the new role.`}
          confirmLabel='Change role'
          pending={saving}
          onConfirm={reason =>
            handleRoleChange(pendingChange.player.id, pendingChange.role, reason)
          }
          onCancel={() => setPendingChange(null)}
        />
      )}
      {loading ? (
        <p className={styles.empty}>Loading...</p>
      ) : (
        <table className={styles.table} {...testId('players-table')}>
          <thead>
            <tr>
              <th>Player</th>
              <th>Role</th>
              <th>Joined</th>
            </tr>
          </thead>
          <tbody>
            {players.map(p => (
              <tr key={p.id}>
                <td>
                  <div className={styles.playerCell}>
                    <Avatar playerId={p.id} spec={p.avatar ?? null} size='sm' />
                    <span>{p.username}</span>
                    {p.id === callerID && <span className={styles.youBadge}>you</span>}
                  </div>
                </td>
                <td>
                  {canChangeRole && p.id !== callerID ? (
                    <select
                      className={`input ${styles.roleSelect}`}
                      aria-label={`Role for ${p.username}`}
                      value={p.role}
                      onChange={e =>
                        setPendingChange({
                          player: p,
                          role: e.target.value as (typeof ROLES)[number],
                        })
                      }
                      disabled={p.role === PlayerRole.Owner}
                      {...testId(`role-select-${p.id}`)}
                    >
                      {ROLES.map(r => (
                        <option key={r} value={r}>
                          {r}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <span className={styles.roleBadge} data-role={p.role}>
                      {p.role}
                    </span>
                  )}
                </td>
                <td className={styles.muted}>{new Date(p.created_at).toLocaleDateString()}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
