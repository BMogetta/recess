package api

import (
	"testing"

	"github.com/google/uuid"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

// Every chat-service response with a schema is validated against it, from
// the real handlers: empty histories, text messages and GIF messages.
func TestResponses_MatchSchemas(t *testing.T) {
	st := newMockStore()
	me, friend, roomID := uuid.New(), uuid.New(), uuid.New()
	st.participants[st.participantKey(roomID, me)] = true
	st.unreadCounts[me] = 2
	router := newGifRouter(st, newFakeGifs(), nil)
	player := sharedmw.RolePlayer

	roomPath := "/api/v1/rooms/" + roomID.String() + "/messages"
	dmPath := "/api/v1/players/" + me.String() + "/dm/" + friend.String()

	// Nothing sent yet: empty lists must still be arrays.
	testutil.CheckResponseSchema(t, "get_room_messages.response", getJSONAs(t, router, roomPath, me, player))
	testutil.CheckResponseSchema(t, "get_dm_history.response", getJSONAs(t, router, dmPath, me, player))

	testutil.CheckResponseSchema(t, "send_room_message.response",
		postJSONAs(t, router, roomPath, me, player, map[string]string{"content": "hello"}))
	testutil.CheckResponseSchema(t, "send_room_message.response",
		postJSONAs(t, router, roomPath, me, player, map[string]string{"gif_id": "abc123"}))
	testutil.CheckResponseSchema(t, "send_dm.response",
		postJSONAs(t, router, "/api/v1/players/"+friend.String()+"/dm", me, player, map[string]string{"content": "hi"}))
	testutil.CheckResponseSchema(t, "send_dm.response",
		postJSONAs(t, router, "/api/v1/players/"+friend.String()+"/dm", me, player, map[string]string{"gif_id": "abc123"}))

	testutil.CheckResponseSchema(t, "get_room_messages.response", getJSONAs(t, router, roomPath, me, player))
	testutil.CheckResponseSchema(t, "get_dm_history.response", getJSONAs(t, router, dmPath, me, player))
	testutil.CheckResponseSchema(t, "get_dm_unread_count.response",
		getJSONAs(t, router, "/api/v1/players/"+me.String()+"/dm/unread", me, player))

	testutil.CheckResponseSchema(t, "get_gif_config.response", getJSONAs(t, router, "/api/v1/dm/gifs/config", me, player))
	testutil.CheckResponseSchema(t, "get_gif_config.response",
		getJSONAs(t, newGifRouter(st, nil, nil), "/api/v1/dm/gifs/config", me, player))
	testutil.CheckResponseSchema(t, "search_gifs.response", getJSONAs(t, router, "/api/v1/dm/gifs?q=dance&lang=es", me, player))
}
