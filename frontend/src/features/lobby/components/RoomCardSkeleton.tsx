import styles from './RoomCard.module.css'

// Placeholders fill the card's two-row grid in reading order: code and
// occupancy on top, game and join below.
export function RoomCardSkeleton() {
  return (
    <div className={styles.card} aria-hidden='true'>
      <span className='skeleton' style={{ width: 90, height: 18 }} />
      <span className='skeleton' style={{ width: 70, height: 14, justifySelf: 'end' }} />
      <span className='skeleton' style={{ width: 60, height: 12 }} />
      <span
        className='skeleton'
        style={{ width: 50, height: 26, borderRadius: 3, justifySelf: 'end' }}
      />
    </div>
  )
}
