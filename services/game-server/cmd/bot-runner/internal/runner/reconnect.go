package runner

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/gorilla/websocket"
)

// ws-gateway close codes (shared/ws). Both mean the socket's access token can
// no longer be used: 4001 when it expired, 4003 when its session was revoked.
// Redialing logs in first (client.dialWS), so either way the new socket
// carries a fresh token from a new session.
const (
	closeTokenExpired   = 4001
	closeSessionRevoked = 4003
)

var (
	// redialAttempts bounds one reconnection: a gateway that keeps refusing
	// the bot is not retried forever. Variables so tests can shorten them.
	redialAttempts  = 6
	redialBaseDelay = 250 * time.Millisecond
	redialMaxDelay  = 8 * time.Second
)

// closeCode returns the WebSocket close code carried by a read error, or 0
// when the socket dropped without a close frame.
func closeCode(err error) int {
	var ce *websocket.CloseError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return 0
}

// redial runs dial with exponential backoff until it succeeds, redialAttempts
// is reached or ctx is done.
func (r *Runner) redial(ctx context.Context, dial func(context.Context) (*websocket.Conn, error)) (*websocket.Conn, error) {
	delay := redialBaseDelay
	for attempt := 1; ; attempt++ {
		conn, err := dial(ctx)
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt >= redialAttempts {
			return nil, err
		}
		r.log.WarnContext(ctx, "websocket dial failed, retrying", "attempt", attempt, "error", err)
		if err := sleepCtx(ctx, delay); err != nil {
			return nil, err
		}
		delay = min(delay*2, redialMaxDelay)
	}
}

// roomLink owns the room socket of one game. When the socket closes (token
// expiry 4001, session revoked 4003, gateway restart) it redials in the
// background, logging in again first, and swaps the new socket in. The game
// loop keeps playing by polling the session state meanwhile, so nothing is
// lost while the link is down.
type roomLink struct {
	r      *Runner
	ctx    context.Context // game scope: cancelled when the game ends
	roomID string
	log    *slog.Logger

	conn     *websocket.Conn
	events   <-chan wsEvent
	readErr  <-chan error
	stopPump chan struct{}
	unblock  func()

	// redialed delivers the new socket of a reconnection in flight, or is
	// closed when it gave up. nil when no reconnection is running.
	redialed chan *websocket.Conn
}

func (r *Runner) newRoomLink(ctx context.Context, conn *websocket.Conn, roomID string, log *slog.Logger) *roomLink {
	l := &roomLink{r: r, ctx: ctx, roomID: roomID, log: log}
	l.attach(conn)
	return l
}

func (l *roomLink) attach(conn *websocket.Conn) {
	l.conn = conn
	l.stopPump = make(chan struct{})
	l.unblock = unblockOnDone(l.ctx, conn)
	l.events, l.readErr = pumpEvents(conn, l.stopPump)
}

func (l *roomLink) detach() {
	l.unblock()
	close(l.stopPump)
	_ = l.conn.Close()
}

// lost handles a read error on the current socket: it stops listening to it
// and starts one background reconnection.
func (l *roomLink) lost(err error) {
	l.readErr = nil
	if l.ctx.Err() != nil || l.redialed != nil {
		return
	}
	l.log.Warn("room socket lost, reconnecting and polling meanwhile", "close_code", closeCode(err), "error", err)
	ch := make(chan *websocket.Conn, 1)
	l.redialed = ch
	go func() {
		conn, err := l.r.redial(l.ctx, func(ctx context.Context) (*websocket.Conn, error) {
			return l.r.client.DialRoomWS(ctx, l.roomID)
		})
		if err != nil {
			if l.ctx.Err() == nil {
				l.log.Warn("room socket reconnection gave up, playing on by polling", "error", err)
			}
			close(ch)
			return
		}
		ch <- conn
	}()
}

// reconnected swaps in the socket a reconnection delivered.
func (l *roomLink) reconnected(conn *websocket.Conn, ok bool) {
	l.redialed = nil
	if !ok {
		return
	}
	l.detach()
	l.attach(conn)
	l.log.Info("room socket reconnected")
}

// close releases the current socket and any socket a reconnection still in
// flight delivers. The caller cancels ctx first so that reconnection stops.
func (l *roomLink) close() {
	if ch := l.redialed; ch != nil {
		go func() {
			if conn, ok := <-ch; ok {
				_ = conn.Close()
			}
		}()
	}
	l.detach()
}
