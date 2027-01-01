package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/recess/shared/testutil"
)

func TestLookupBotIDs(t *testing.T) {
	ctx := context.Background()
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	bot, human := uuid.New(), uuid.New()
	if _, err := conn.Exec(ctx,
		`INSERT INTO players (id, username, is_bot) VALUES ($1, 'bot_easy_1', TRUE), ($2, 'bot_lookalike', FALSE)`,
		bot, human); err != nil {
		t.Fatal(err)
	}

	got, err := LookupBotIDs(ctx, testutil.NewServiceDSN(t, dsn, testutil.RoleGame),
		[]string{"bot_easy_1", "bot_lookalike", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	// Only accounts flagged as bots resolve.
	if want := map[string]uuid.UUID{"bot_easy_1": bot}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
