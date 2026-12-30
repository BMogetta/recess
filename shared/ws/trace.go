package ws

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/recess/shared/tracing"
)

// playerTracePrefix starts a player-channel message that carries trace
// context. NewPlayerMessage always writes the trace key first, so the
// gateway can strip it without re-encoding the event.
const playerTracePrefix = `{"_trace":`

// NewRoomMessage builds the payload to PUBLISH on a room channel: event
// wrapped in a FilteredEnvelope, with the trace context of ctx when present.
func NewRoomMessage(ctx context.Context, spectators bool, event any) ([]byte, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	return json.Marshal(FilteredEnvelope{
		Spectators: spectators,
		Data:       data,
		Trace:      tracing.Inject(ctx),
	})
}

// NewParticipantsRoomMessage is NewRoomMessage for an event only the room's
// participants may receive (FilteredEnvelope.Participants).
func NewParticipantsRoomMessage(ctx context.Context, event any) ([]byte, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	return json.Marshal(FilteredEnvelope{
		Participants: true,
		Data:         data,
		Trace:        tracing.Inject(ctx),
	})
}

// NewPlayerMessage builds the payload to PUBLISH on a player channel. Player
// channel messages are the raw client event JSON; when ctx carries a span, a
// leading "_trace" key holds its W3C trace context:
//
//	{"_trace":{"traceparent":"00-..."},"type":"...","payload":...}
//
// ws-gateway strips "_trace" (see DecodePlayerMessage) before delivery. A
// gateway build that predates this forwards it as an extra key that clients
// ignore.
func NewPlayerMessage(ctx context.Context, event any) ([]byte, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	carrier := tracing.Inject(ctx)
	if len(carrier) == 0 || len(data) < 2 || data[0] != '{' {
		return data, nil
	}
	tr, err := json.Marshal(carrier)
	if err != nil {
		return data, nil
	}
	out := append([]byte(playerTracePrefix), tr...)
	if rest := bytes.TrimSpace(data[1:]); len(rest) > 0 && rest[0] != '}' {
		out = append(out, ',')
	}
	out = append(out, data[1:]...)
	return out, nil
}

// DecodePlayerMessage splits a player-channel message into the bytes to
// deliver to clients and the optional trace carrier. Messages without a
// leading "_trace" key (older publishers) are returned unchanged.
func DecodePlayerMessage(msg []byte) (client []byte, carrier map[string]string) {
	if !bytes.HasPrefix(msg, []byte(playerTracePrefix)) {
		return msg, nil
	}
	body := msg[len(playerTracePrefix):]
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&carrier); err != nil {
		return msg, nil
	}
	rest := bytes.TrimLeft(body[dec.InputOffset():], " \t\r\n")
	switch {
	case len(rest) > 0 && rest[0] == ',':
		client = append([]byte{'{'}, rest[1:]...)
	case len(rest) > 0 && rest[0] == '}':
		client = []byte("{}")
	default:
		return msg, nil
	}
	return client, carrier
}

// DecodeRoomMessage parses a room-channel payload. The returned envelope's
// Trace field holds the publisher's trace carrier, if any.
func DecodeRoomMessage(msg []byte) (FilteredEnvelope, error) {
	var env FilteredEnvelope
	err := json.Unmarshal(msg, &env)
	return env, err
}
