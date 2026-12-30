package avatar

import (
	"context"
	"errors"
	"fmt"
	"testing"

	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc"
)

type fakeAvatars struct {
	calls [][]string
	err   error
	// override replaces the default spec returned for an id.
	override map[string]*userv1.AvatarSpec
}

func (f *fakeAvatars) GetAvatars(_ context.Context, in *userv1.GetAvatarsRequest, _ ...grpc.CallOption) (*userv1.GetAvatarsResponse, error) {
	f.calls = append(f.calls, append([]string(nil), in.PlayerIds...))
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]*userv1.AvatarSpec, len(in.PlayerIds))
	for _, id := range in.PlayerIds {
		if o, ok := f.override[id]; ok {
			out[id] = o
			continue
		}
		out[id] = ToProto(Default(id))
	}
	return &userv1.GetAvatarsResponse{Avatars: out}, nil
}

func TestLookupDeduplicatesIntoOneCall(t *testing.T) {
	f := &fakeAvatars{}
	got, err := Lookup(context.Background(), f, []string{"a", "b", "a", "", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || len(f.calls[0]) != 2 {
		t.Fatalf("calls = %v, want one call with [a b]", f.calls)
	}
	if !Equal(got["a"], Default("a")) || !Equal(got["b"], Default("b")) {
		t.Fatalf("specs do not match the defaults: %v", got)
	}
}

func TestLookupSkipsCallForNoIDs(t *testing.T) {
	f := &fakeAvatars{}
	for _, ids := range [][]string{nil, {}, {""}} {
		got, err := Lookup(context.Background(), f, ids)
		if err != nil || got != nil {
			t.Fatalf("Lookup(%v) = %v, %v; want nil, nil", ids, got, err)
		}
	}
	if got, err := Lookup(context.Background(), nil, []string{"a"}); err != nil || got != nil {
		t.Fatalf("nil client: got %v, %v", got, err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("unexpected calls: %v", f.calls)
	}
}

func TestLookupReturnsErrorWhenUserServiceFails(t *testing.T) {
	f := &fakeAvatars{err: errors.New("unavailable")}
	got, err := Lookup(context.Background(), f, []string{"a"})
	if err == nil || got != nil {
		t.Fatalf("got %v, %v; want nil and an error", got, err)
	}
}

func TestLookupDropsInvalidSpecs(t *testing.T) {
	f := &fakeAvatars{override: map[string]*userv1.AvatarSpec{
		"bad": {Version: 1, Style: Style, Options: map[string]string{"hair": "<script>"}},
	}}
	got, err := Lookup(context.Background(), f, []string{"bad", "good"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["bad"]; ok {
		t.Fatal("invalid spec was kept")
	}
	if _, ok := got["good"]; !ok {
		t.Fatal("valid spec was dropped")
	}
}

func TestLookupSplitsAboveTheLimit(t *testing.T) {
	ids := make([]string, MaxLookupIDs+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("p%d", i)
	}
	f := &fakeAvatars{}
	got, err := Lookup(context.Background(), f, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || len(f.calls[0]) != MaxLookupIDs || len(f.calls[1]) != 1 {
		t.Fatalf("got %d calls, want %d + 1 ids", len(f.calls), MaxLookupIDs)
	}
	if len(got) != len(ids) {
		t.Fatalf("got %d specs, want %d", len(got), len(ids))
	}
}

func TestProtoRoundTrip(t *testing.T) {
	s := Default("00000000-0000-0000-0000-000000000000")
	if !Equal(FromProto(ToProto(s)), s) {
		t.Fatal("round trip changed the spec")
	}
	other := Default("11111111-1111-1111-1111-111111111111")
	if Equal(s, other) {
		t.Fatal("different specs compare equal")
	}
}
