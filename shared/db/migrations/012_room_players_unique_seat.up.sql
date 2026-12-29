-- =============================================================================
-- 012_room_players_unique_seat.up.sql
--
-- One player per seat in a room. Joins used to pick seat = number of players,
-- so a join after a leave could reuse an occupied seat. Rooms that already
-- have duplicate seats are renumbered (by seat, then join time) before the
-- constraint is added.
-- =============================================================================

WITH dup_rooms AS (
    SELECT DISTINCT room_id
    FROM room_players
    GROUP BY room_id, seat
    HAVING COUNT(*) > 1
),
renumbered AS (
    SELECT rp.room_id, rp.player_id,
           ROW_NUMBER() OVER (PARTITION BY rp.room_id
                              ORDER BY rp.seat, rp.joined_at, rp.player_id) - 1 AS new_seat
    FROM room_players rp
    JOIN dup_rooms d ON d.room_id = rp.room_id
)
UPDATE room_players rp
SET seat = r.new_seat
FROM renumbered r
WHERE rp.room_id = r.room_id
  AND rp.player_id = r.player_id
  AND rp.seat <> r.new_seat;

ALTER TABLE room_players
    ADD CONSTRAINT room_players_room_seat_uniq UNIQUE (room_id, seat);
