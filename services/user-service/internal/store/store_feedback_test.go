package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/testutil"
)

func newFeedbackEnv(t *testing.T) testEnv {
	t.Helper()
	migrations := append(migrationsUpToProfileIdentity, testutil.MigrationDefaultAvatars, testutil.MigrationPlayerFeedback)
	return newTestEnvFromDSN(t, testutil.NewTestDB(t, migrations...))
}

func TestFeedbackFlow(t *testing.T) {
	env := newFeedbackEnv(t)
	ctx := context.Background()
	sender := env.seedPlayer(t, "sender")

	plain, err := env.store.CreateFeedback(ctx, store.CreateFeedbackParams{
		PlayerID: sender, Category: "suggestion", Description: "more games",
		AppVersion: "1.2.3", Route: "/",
	})
	if err != nil {
		t.Fatalf("CreateFeedback: %v", err)
	}
	if plain.PlayerID != sender || plain.Status != store.FeedbackStatusNew || plain.HasScreenshot {
		t.Fatalf("unexpected entry: %+v", plain)
	}

	png := []byte("\x89PNG\r\n\x1a\nrest")
	shot, err := env.store.CreateFeedback(ctx, store.CreateFeedbackParams{
		PlayerID: sender, Category: "bug", Description: "board flickers",
		AppVersion: "1.2.3", Route: "/game/$sessionId", Screenshot: png, ScreenshotType: "image/png",
	})
	if err != nil {
		t.Fatalf("CreateFeedback with screenshot: %v", err)
	}
	if !shot.HasScreenshot {
		t.Fatal("expected has_screenshot")
	}

	got, err := env.store.GetFeedbackScreenshot(ctx, shot.ID)
	if err != nil || string(got.Data) != string(png) || got.ContentType != "image/png" {
		t.Fatalf("GetFeedbackScreenshot = %+v, %v", got, err)
	}
	if _, err := env.store.GetFeedbackScreenshot(ctx, plain.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("entry without screenshot: want ErrNotFound, got %v", err)
	}
	if _, err := env.store.GetFeedbackScreenshot(ctx, uuid.New()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing entry: want ErrNotFound, got %v", err)
	}

	all, err := env.store.ListFeedback(ctx, "", 50, 0)
	if err != nil || len(all) != 2 || all[0].ID != shot.ID {
		t.Fatalf("ListFeedback all = %+v, %v (want newest first)", all, err)
	}

	if err := env.store.SetFeedbackStatus(ctx, plain.ID, store.FeedbackStatusClosed); err != nil {
		t.Fatalf("SetFeedbackStatus: %v", err)
	}
	if err := env.store.SetFeedbackStatus(ctx, uuid.New(), store.FeedbackStatusSeen); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing entry: want ErrNotFound, got %v", err)
	}
	closed, err := env.store.ListFeedback(ctx, store.FeedbackStatusClosed, 50, 0)
	if err != nil || len(closed) != 1 || closed[0].ID != plain.ID {
		t.Fatalf("ListFeedback closed = %+v, %v", closed, err)
	}
	fresh, err := env.store.ListFeedback(ctx, store.FeedbackStatusNew, 50, 0)
	if err != nil || len(fresh) != 1 || fresh[0].ID != shot.ID {
		t.Fatalf("ListFeedback new = %+v, %v", fresh, err)
	}
}

// The table's checks back the handler's: a row the handler would refuse
// cannot be written by another code path either.
func TestFeedback_DatabaseRejectsInvalidRows(t *testing.T) {
	env := newFeedbackEnv(t)
	ctx := context.Background()
	sender := env.seedPlayer(t, "sender")

	base := store.CreateFeedbackParams{PlayerID: sender, Category: "bug", Description: "x", AppVersion: "1", Route: "/"}
	cases := map[string]func(p *store.CreateFeedbackParams){
		"unknown category":  func(p *store.CreateFeedbackParams) { p.Category = "rant" },
		"empty description": func(p *store.CreateFeedbackParams) { p.Description = "" },
		"unsupported type": func(p *store.CreateFeedbackParams) {
			p.Screenshot, p.ScreenshotType = []byte("GIF89a"), "image/gif"
		},
		"oversized image": func(p *store.CreateFeedbackParams) {
			p.Screenshot, p.ScreenshotType = make([]byte, 1<<20+1), "image/png"
		},
	}
	for name, mutate := range cases {
		p := base
		mutate(&p)
		if _, err := env.store.CreateFeedback(ctx, p); err == nil {
			t.Errorf("%s: expected a constraint error", name)
		}
	}
}
