package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/chat-service/internal/gif"
	"github.com/recess/services/chat-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

// fakeGifs is a GifSource with a fixed set of served GIFs.
type fakeGifs struct {
	enabled   bool
	searchErr error
	lookupErr error
	served    map[string]gif.Gif
	queries   []string
}

func newFakeGifs() *fakeGifs {
	return &fakeGifs{enabled: true, served: map[string]gif.Gif{
		"abc123": {ID: "abc123", Title: "Dance", URL: "https://media1.giphy.com/media/abc123/200w.webp", StillURL: "https://media1.giphy.com/media/abc123/200w_s.gif", Width: 200, Height: 150},
	}}
}

func (f *fakeGifs) Enabled() bool { return f.enabled }

func (f *fakeGifs) Search(_ context.Context, q, lang string, offset int) (gif.Page, error) {
	f.queries = append(f.queries, q+"|"+lang)
	if f.searchErr != nil {
		return gif.Page{}, f.searchErr
	}
	if offset != 0 {
		return gif.Page{}, gif.ErrInvalidOffset
	}
	return gif.Page{Items: []gif.Gif{f.served["abc123"]}}, nil
}

func (f *fakeGifs) Lookup(_ context.Context, id string) (gif.Gif, error) {
	if f.lookupErr != nil {
		return gif.Gif{}, f.lookupErr
	}
	g, ok := f.served[id]
	if !ok {
		return gif.Gif{}, gif.ErrNotFound
	}
	return g, nil
}

func newGifRouter(st store.Store, gifs GifSource, flags map[string]bool) http.Handler {
	pub := &Publisher{rdb: nil}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, pub, noopAuth, nil, "chat-service-test", newMockUserChecker(), stubFlags{flags: flags}, nil, nil, gifs)
}

func TestGifConfig(t *testing.T) {
	cases := []struct {
		name  string
		gifs  GifSource
		flags map[string]bool
		want  bool
	}{
		{"no source", nil, nil, false},
		{"no key", &fakeGifs{enabled: false}, nil, false},
		{"flag off", newFakeGifs(), map[string]bool{FlagChatGifsEnabled: false}, false},
		{"on", newFakeGifs(), nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := getJSONAs(t, newGifRouter(newMockStore(), c.gifs, c.flags), "/api/v1/dm/gifs/config", uuid.New(), sharedmw.RolePlayer)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			if got := decodeResponse[map[string]bool](t, rec)["enabled"]; got != c.want {
				t.Fatalf("enabled = %v, want %v", got, c.want)
			}
		})
	}
}

func TestSearchGifs(t *testing.T) {
	gifs := newFakeGifs()
	rec := getJSONAs(t, newGifRouter(newMockStore(), gifs, nil), "/api/v1/dm/gifs?q=dance&lang=es", uuid.New(), sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	page := decodeResponse[gif.Page](t, rec)
	if len(page.Items) != 1 || page.Items[0].ID != "abc123" {
		t.Fatalf("page = %+v", page)
	}
	if len(gifs.queries) != 1 || gifs.queries[0] != "dance|es" {
		t.Fatalf("queries = %v", gifs.queries)
	}
}

func TestSearchGifs_Errors(t *testing.T) {
	cases := []struct {
		name       string
		gifs       GifSource
		flags      map[string]bool
		path       string
		wantStatus int
		wantError  string
	}{
		{"no key", &fakeGifs{enabled: false}, nil, "/api/v1/dm/gifs?q=x", http.StatusServiceUnavailable, "gif_search_disabled"},
		{"nil source", nil, nil, "/api/v1/dm/gifs?q=x", http.StatusServiceUnavailable, "gif_search_disabled"},
		{"gif flag off", newFakeGifs(), map[string]bool{FlagChatGifsEnabled: false}, "/api/v1/dm/gifs?q=x", http.StatusServiceUnavailable, "gif_search_disabled"},
		{"chat flag off", newFakeGifs(), map[string]bool{FlagChatEnabled: false}, "/api/v1/dm/gifs?q=x", http.StatusServiceUnavailable, "chat_disabled"},
		{"busy", &fakeGifs{enabled: true, searchErr: &gif.BusyError{RetryAfter: 90 * time.Second}}, nil, "/api/v1/dm/gifs?q=x", http.StatusTooManyRequests, "gif_search_busy"},
		{"upstream", &fakeGifs{enabled: true, searchErr: gif.ErrUpstream}, nil, "/api/v1/dm/gifs?q=x", http.StatusServiceUnavailable, "gif_search_unavailable"},
		{"bad offset", newFakeGifs(), nil, "/api/v1/dm/gifs?q=x&offset=abc", http.StatusBadRequest, "invalid offset"},
		{"offset off page", newFakeGifs(), nil, "/api/v1/dm/gifs?q=x&offset=5", http.StatusBadRequest, "invalid offset"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := getJSONAs(t, newGifRouter(newMockStore(), c.gifs, c.flags), c.path, uuid.New(), sharedmw.RolePlayer)
			if rec.Code != c.wantStatus {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.wantStatus, rec.Body.String())
			}
			if got := decodeResponse[map[string]string](t, rec)["error"]; got != c.wantError {
				t.Fatalf("error = %q, want %q", got, c.wantError)
			}
			if c.wantStatus == http.StatusTooManyRequests && rec.Header().Get("Retry-After") != "90" {
				t.Errorf("Retry-After = %q, want 90", rec.Header().Get("Retry-After"))
			}
		})
	}
}

func TestSendRoomMessage_Gif(t *testing.T) {
	st := newMockStore()
	roomID, playerID := uuid.New(), uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	router := newGifRouter(st, newFakeGifs(), nil)
	path := "/api/v1/rooms/" + roomID.String() + "/messages"

	rec := postJSONAs(t, router, path, playerID, sharedmw.RolePlayer, map[string]string{"gif_id": "abc123"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	msg := decodeResponse[store.RoomMessage](t, rec)
	if msg.Gif == nil || msg.Gif.URL != "https://media1.giphy.com/media/abc123/200w.webp" || msg.Content != "" {
		t.Fatalf("message = %+v, want the served GIF and no content", msg)
	}
	if got := st.roomMessages[roomID]; len(got) != 1 || got[0].Gif == nil || got[0].Gif.ID != "abc123" {
		t.Fatalf("stored = %+v", got)
	}
}

func TestSendRoomMessage_GifRejected(t *testing.T) {
	cases := []struct {
		name       string
		gifs       GifSource
		flags      map[string]bool
		body       map[string]string
		wantStatus int
	}{
		{"not served", newFakeGifs(), nil, map[string]string{"gif_id": "zzz999"}, http.StatusBadRequest},
		{"content and gif", newFakeGifs(), nil, map[string]string{"gif_id": "abc123", "content": "hi"}, http.StatusBadRequest},
		{"neither", newFakeGifs(), nil, map[string]string{}, http.StatusBadRequest},
		{"no key", &fakeGifs{enabled: false}, nil, map[string]string{"gif_id": "abc123"}, http.StatusServiceUnavailable},
		{"flag off", newFakeGifs(), map[string]bool{FlagChatGifsEnabled: false}, map[string]string{"gif_id": "abc123"}, http.StatusServiceUnavailable},
		{"redis down", &fakeGifs{enabled: true, lookupErr: errors.New("dial tcp: refused")}, nil, map[string]string{"gif_id": "abc123"}, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newMockStore()
			roomID, playerID := uuid.New(), uuid.New()
			st.participants[st.participantKey(roomID, playerID)] = true
			rec := postJSONAs(t, newGifRouter(st, c.gifs, c.flags), "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, c.body)
			if rec.Code != c.wantStatus {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.wantStatus, rec.Body.String())
			}
			if n := len(st.roomMessages[roomID]); n != 0 {
				t.Fatalf("stored %d messages, want none", n)
			}
		})
	}
}

func TestSendDM_Gif(t *testing.T) {
	st := newMockStore()
	sender, receiver := uuid.New(), uuid.New()
	router := newGifRouter(st, newFakeGifs(), nil)

	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{"gif_id": "abc123"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.directMsgs) != 1 || st.directMsgs[0].Gif == nil || st.directMsgs[0].Gif.ID != "abc123" {
		t.Fatalf("stored = %+v", st.directMsgs)
	}

	rec = postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{"gif_id": "nope"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown gif status %d, want 400", rec.Code)
	}
}
