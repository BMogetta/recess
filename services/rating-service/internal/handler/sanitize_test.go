package handler

import "testing"

func TestSanitizeLog_StripsLineBreaks(t *testing.T) {
	if got := sanitizeLog("tictactoe\nlevel=ERROR msg=forged\r"); got != "tictactoelevel=ERROR msg=forged" {
		t.Fatalf("sanitizeLog = %q", got)
	}
}
