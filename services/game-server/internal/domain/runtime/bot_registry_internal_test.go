package runtime

import (
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/bot"
)

func TestBotRegistry_ReleaseRoom(t *testing.T) {
	r := newBotRegistry()
	roomA, roomB := uuid.New(), uuid.New()
	a1, a2, b1, loose := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	r.register(&bot.BotPlayer{ID: a1}, roomA)
	r.register(&bot.BotPlayer{ID: a2}, roomA)
	r.register(&bot.BotPlayer{ID: b1}, roomB)
	r.register(&bot.BotPlayer{ID: loose}, uuid.Nil)

	if n := r.releaseRoom(roomA); n != 2 {
		t.Fatalf("releaseRoom(A) = %d, want 2", n)
	}
	for _, id := range []uuid.UUID{a1, a2} {
		if _, ok := r.get(id); ok {
			t.Errorf("bot %s of the released room is still registered", id)
		}
	}
	for _, id := range []uuid.UUID{b1, loose} {
		if _, ok := r.get(id); !ok {
			t.Errorf("bot %s of another room was released", id)
		}
	}
	if n := r.releaseRoom(roomA); n != 0 {
		t.Fatalf("releasing a room twice = %d, want 0", n)
	}
	if len(r.byRoom) != 1 || len(r.roomOf) != 1 {
		t.Fatalf("room index left behind: byRoom=%v roomOf=%v", r.byRoom, r.roomOf)
	}
}

func TestBotRegistry_UnregisterAndMove(t *testing.T) {
	r := newBotRegistry()
	roomA, roomB := uuid.New(), uuid.New()
	id := uuid.New()
	r.register(&bot.BotPlayer{ID: id}, roomA)
	// Registered again for another room: it now belongs to that one only.
	r.register(&bot.BotPlayer{ID: id}, roomB)
	if n := r.releaseRoom(roomA); n != 0 {
		t.Fatalf("releaseRoom(A) = %d, want 0 after the bot moved", n)
	}
	r.unregister(id)
	if r.size() != 0 || len(r.byRoom) != 0 || len(r.roomOf) != 0 {
		t.Fatalf("unregister left state: bots=%d byRoom=%v roomOf=%v", r.size(), r.byRoom, r.roomOf)
	}
}

func TestReleaseRoomBots_NilService(t *testing.T) {
	var svc *Service
	svc.ReleaseRoomBots(uuid.New()) // the ready timeout handler may run without a service
}
