package events_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/recess/shared/events"
)

// TestNamesAreNotSpelledAsLiterals fails when non-test service code spells an
// event, channel, queue or task name as a string literal instead of using
// the constant from this package (or the key helpers of shared/ws), so a
// rename on one side cannot silently leave the other side on the old name.
func TestNamesAreNotSpelledAsLiterals(t *testing.T) {
	exact := map[string]string{}
	for _, name := range []string{
		events.StreamGameSessionFinished,
		events.StreamPlayerBanned,
		events.ChannelPlayerSessionRevoked,
		events.ChannelAdminBroadcastSent,
		events.ChannelPlayerUnbanned,
		events.TaskFriendshipRequested,
		events.TaskFriendshipAccepted,
		events.TaskAchievementUnlocked,
		events.TaskAuditRecord,
	} {
		exact[name] = "the events constant"
	}
	prefixes := map[string]string{
		events.QueueBotActivatePrefix: "events.BotActivateQueue",
		events.TaskBotActivatePrefix:  "events.BotActivateTaskType",
		"ws:room:":                    "ws.RoomChannelKey",
		"ws:player:":                  "ws.PlayerChannelKey",
	}

	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join("..", "..", "services"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if _, ok := n.(*ast.ImportSpec); ok {
				return false
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			if use, ok := exact[s]; ok {
				t.Errorf("%s: %q is spelled as a literal; use %s", fset.Position(lit.Pos()), s, use)
			}
			for prefix, use := range prefixes {
				if strings.HasPrefix(s, prefix) {
					t.Errorf("%s: %q spells the %q prefix; use %s", fset.Position(lit.Pos()), s, prefix, use)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBotActivateNames(t *testing.T) {
	const bot = "6a1f6e0e-8a4a-4bd4-9d0c-7a3c3f0f2a11"
	if got := events.BotActivateQueue(bot); got != "bot-activate:"+bot {
		t.Errorf("BotActivateQueue = %q", got)
	}
	if got := events.BotActivateTaskType(bot); got != "bot:activate:"+bot {
		t.Errorf("BotActivateTaskType = %q", got)
	}
}
