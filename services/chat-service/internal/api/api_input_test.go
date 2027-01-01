package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/chat-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

func TestMessageBodyValidate(t *testing.T) {
	cases := []struct {
		name    string
		body    messageBody
		wantErr string
		want    string
	}{
		{name: "text", body: messageBody{Content: "hi"}, want: "hi"},
		{name: "trimmed", body: messageBody{Content: "  hi \n"}, want: "hi"},
		{name: "at the limit", body: messageBody{Content: strings.Repeat("é", MaxMessageRunes)}, want: strings.Repeat("é", MaxMessageRunes)},
		{name: "emoji sequence", body: messageBody{Content: "\U0001F468\u200D\U0001F469"}, want: "\U0001F468\u200D\U0001F469"},
		{name: "too long", body: messageBody{Content: strings.Repeat("a", MaxMessageRunes+1)}, wantErr: "content is too long"},
		{name: "spaces", body: messageBody{Content: "   \t\n"}, wantErr: "content is blank"},
		{name: "invisible", body: messageBody{Content: "\u200B\u200D\uFE0F\u2800\u3164"}, wantErr: "content is blank"},
		{name: "empty", body: messageBody{}, wantErr: "content is required"},
		{name: "gif", body: messageBody{GifID: "abc"}},
		{name: "both", body: messageBody{Content: "hi", GifID: "abc"}, wantErr: "send either content or gif_id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.body
			if got := b.validate(); got != tc.wantErr {
				t.Fatalf("validate() = %q, want %q", got, tc.wantErr)
			}
			if tc.wantErr == "" && b.Content != tc.want {
				t.Fatalf("content = %q, want %q", b.Content, tc.want)
			}
		})
	}
}

func TestSendRoomMessage_RefusesBlankAndOversized(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	router := newTestRouter(st)

	for _, content := range []string{"   ", "\u200B", strings.Repeat("a", MaxMessageRunes+1)} {
		rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, map[string]string{"content": content})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("content of %d bytes: expected 400, got %d", len(content), rec.Code)
		}
	}
	if len(st.roomMessages[roomID]) != 0 {
		t.Fatal("a refused message must not be stored")
	}

	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, map[string]string{"content": "  gg  "})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := st.roomMessages[roomID][0].Content; got != "gg" {
		t.Fatalf("stored content = %q, want the trimmed text", got)
	}
}

func TestSendDM_RefusesBlankAndOversized(t *testing.T) {
	st := newMockStore()
	sender, receiver := uuid.New(), uuid.New()
	router := newTestRouter(st)

	for _, content := range []string{"\n\t", strings.Repeat("a", MaxMessageRunes+1)} {
		rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{"content": content})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("content of %d bytes: expected 400, got %d", len(content), rec.Code)
		}
	}
	if len(st.directMsgs) != 0 {
		t.Fatal("a refused DM must not be stored")
	}
}

func TestSendMessageSchemas_BoundContent(t *testing.T) {
	reg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"send_room_message.request", "send_dm.request"} {
		ok, _ := json.Marshal(map[string]string{"content": strings.Repeat("a", MaxMessageRunes)})
		if err := reg.ValidateJSON(name, ok); err != nil {
			t.Errorf("%s: %d characters refused: %v", name, MaxMessageRunes, err)
		}
		long, _ := json.Marshal(map[string]string{"content": strings.Repeat("a", MaxMessageRunes+1)})
		if reg.ValidateJSON(name, long) == nil {
			t.Errorf("%s: %d characters accepted", name, MaxMessageRunes+1)
		}
	}
}

func TestGetRoomMessages_HiddenRedactedForPlayers(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	gif := &store.MessageGif{ID: "abc"}
	st.roomMessages[roomID] = []store.RoomMessage{
		{ID: uuid.New(), RoomID: roomID, PlayerID: playerID, Content: "visible", CreatedAt: time.Now()},
		{ID: uuid.New(), RoomID: roomID, PlayerID: playerID, Content: "removed", Hidden: true, CreatedAt: time.Now()},
		{ID: uuid.New(), RoomID: roomID, PlayerID: playerID, Gif: gif, Hidden: true, CreatedAt: time.Now()},
	}
	router := newTestRouter(st)

	read := func(role string) []store.RoomMessage {
		t.Helper()
		rec := getJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, role)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", role, rec.Code)
		}
		var resp struct {
			Items []store.RoomMessage `json:"items"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatal(err)
		}
		return resp.Items
	}

	items := read(sharedmw.RolePlayer)
	if items[0].Content != "visible" {
		t.Errorf("visible message changed: %+v", items[0])
	}
	for _, m := range items[1:] {
		if !m.Hidden || m.Content != "" || m.Gif != nil {
			t.Errorf("hidden message leaks to a player: %+v", m)
		}
	}

	for _, role := range []string{sharedmw.RoleManager, sharedmw.RoleOwner} {
		items = read(role)
		if items[1].Content != "removed" || items[2].Gif == nil {
			t.Errorf("%s must keep hidden content: %+v", role, items[1:])
		}
	}
	// The store's own rows are untouched.
	if st.roomMessages[roomID][1].Content != "removed" {
		t.Fatal("redaction changed the stored message")
	}
}
