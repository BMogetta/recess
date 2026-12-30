package taskoutbox_test

import (
	"testing"

	"github.com/recess/shared/testutil"
)

// One Postgres/Redis container serves the whole package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }
