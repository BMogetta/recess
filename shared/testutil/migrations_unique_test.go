package testutil

import "testing"

func TestCheckUniqueVersions(t *testing.T) {
	if err := checkUniqueVersions([]Migration{"001_a.up.sql", "002_b.up.sql"}); err != nil {
		t.Fatalf("unique versions: unexpected error %v", err)
	}
	err := checkUniqueVersions([]Migration{"031_a.up.sql", "031_b.up.sql"})
	if err == nil {
		t.Fatal("duplicate versions: expected an error")
	}
}
