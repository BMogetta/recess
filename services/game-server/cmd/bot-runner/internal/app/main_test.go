package app

import (
	"testing"

	"github.com/recess/shared/testutil"
)

// One Postgres container serves the whole package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }
