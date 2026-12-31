package main

import "errors"

// githubOAuth reads the GitHub OAuth app credentials. Both are required,
// except in TEST_MODE, where players sign in through /auth/test-login and the
// local test stack should run without a GitHub app. Even then a half-set pair
// is refused: it is a typo, not a choice.
func githubOAuth(testMode bool, getenv func(string) string) (clientID, clientSecret string, err error) {
	clientID = getenv("GITHUB_CLIENT_ID")
	clientSecret = getenv("GITHUB_CLIENT_SECRET")
	switch {
	case clientID != "" && clientSecret != "":
		return clientID, clientSecret, nil
	case clientID == "" && clientSecret == "" && testMode:
		return "", "", nil
	case testMode:
		return "", "", errors.New("set both GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET, or neither in TEST_MODE")
	default:
		return "", "", errors.New("GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET are required unless TEST_MODE=true")
	}
}
