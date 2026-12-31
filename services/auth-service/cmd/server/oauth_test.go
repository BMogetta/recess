package main

import "testing"

func TestGitHubOAuth(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	both := map[string]string{"GITHUB_CLIENT_ID": "id", "GITHUB_CLIENT_SECRET": "secret"}
	onlyID := map[string]string{"GITHUB_CLIENT_ID": "id"}
	onlySecret := map[string]string{"GITHUB_CLIENT_SECRET": "secret"}

	tests := []struct {
		name     string
		testMode bool
		vars     map[string]string
		wantErr  bool
		wantID   string
	}{
		{"both set", false, both, false, "id"},
		{"both set in test mode", true, both, false, "id"},
		{"none in test mode", true, nil, false, ""},
		{"none outside test mode", false, nil, true, ""},
		{"only id outside test mode", false, onlyID, true, ""},
		{"only secret outside test mode", false, onlySecret, true, ""},
		{"only id in test mode", true, onlyID, true, ""},
		{"only secret in test mode", true, onlySecret, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, secret, err := githubOAuth(tt.testMode, env(tt.vars))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if id != tt.wantID {
				t.Errorf("clientID = %q, want %q", id, tt.wantID)
			}
			if tt.wantErr && (id != "" || secret != "") {
				t.Errorf("credentials returned with an error: %q, %q", id, secret)
			}
		})
	}
}
