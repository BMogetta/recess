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
// Queue names are plain words ("game", "user") that also appear as log keys
// and JSON fields, so they are flagged only where a queue is named: see
// queueNameLiterals.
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
	queues := map[string]bool{
		events.QueueGame:         true,
		events.QueueMatch:        true,
		events.QueueNotification: true,
		events.QueueUser:         true,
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
		for _, lit := range queueNameLiterals(file) {
			if s, err := strconv.Unquote(lit.Value); err == nil && queues[s] {
				t.Errorf("%s: queue %q is spelled as a literal; use the events.Queue constant", fset.Position(lit.Pos()), s)
			}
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

// queueNameLiterals returns the string literals of file that name an Asynq
// queue: arguments of a call whose function name mentions a queue
// (asynq.Queue, asynqx.NewQueueCollector) or of asynqarchive.New, keys of a
// Queues map, values of a Queue field, and constants or variables whose name
// mentions a queue.
func queueNameLiterals(file *ast.File) []*ast.BasicLit {
	var lits []*ast.BasicLit
	add := func(e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			lits = append(lits, lit)
		}
	}
	mentionsQueue := func(name string) bool { return strings.Contains(strings.ToLower(name), "queue") }
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			name := ""
			switch fun := n.Fun.(type) {
			case *ast.Ident:
				name = fun.Name
			case *ast.SelectorExpr:
				name = fun.Sel.Name
				if x, ok := fun.X.(*ast.Ident); ok && x.Name == "asynqarchive" {
					name = "queue"
				}
			}
			if mentionsQueue(name) {
				for _, arg := range n.Args {
					add(arg)
				}
			}
		case *ast.KeyValueExpr:
			key, ok := n.Key.(*ast.Ident)
			if !ok {
				return true
			}
			switch key.Name {
			case "Queue":
				add(n.Value)
			case "Queues":
				if m, ok := n.Value.(*ast.CompositeLit); ok {
					for _, elt := range m.Elts {
						if kv, ok := elt.(*ast.KeyValueExpr); ok {
							add(kv.Key)
						}
					}
				}
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if i < len(n.Values) && mentionsQueue(name.Name) {
					add(n.Values[i])
				}
			}
		}
		return true
	})
	return lits
}

func TestQueueNameLiterals(t *testing.T) {
	const src = `package p
const defaultQueue = "game"
var other = "game"
func f() {
	asynqx.NewQueueCollector(i, "match")
	asynqarchive.New(i, "user")
	_ = asynq.Queue("notification")
	_ = asynq.Config{Queues: map[string]int{"game": 1}}
	_ = asynq.Task{Queue: "match"}
	log.With("game", 1)
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, lit := range queueNameLiterals(file) {
		got = append(got, lit.Value)
	}
	want := []string{`"game"`, `"match"`, `"user"`, `"notification"`, `"game"`, `"match"`}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("queueNameLiterals = %v, want %v", got, want)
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
