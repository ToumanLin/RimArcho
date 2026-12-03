package app

import "strings"

// steamLogin pairs SteamCMD steps with their results, which can be on the
// same line or on the next nonempty line (including timestamp-only lines).
// account is empty for download progress, which accepts any selected identity.
type steamLogin struct {
	account   string
	pending   string
	identity  bool
	connected bool
	ready     bool
	err       *DownloadError
}

// steamPromptPrefixes are SteamCMD's prompts; the answer's result can follow on the same
// line ("Steam Guard code:OK").
var steamPromptPrefixes = []string{"password:", "steam guard code:", "two-factor code:", "two factor code:", "auth code:", "authenticator code:"}

func (s *steamLogin) read(line string) bool {
	line = strings.TrimSpace(stampRe.ReplaceAllString(line, ""))
	low := strings.ToLower(line)
	for _, p := range steamPromptPrefixes {
		if strings.HasPrefix(low, p) {
			line = strings.TrimSpace(line[len(p):])
			low = strings.ToLower(line)
			break
		}
	}
	if line == "" {
		return false
	}
	step := ""
	switch {
	case strings.Contains(low, "logging in user") || strings.Contains(low, "connecting anonymously"):
		step = "login"
		// a new attempt: an earlier refusal no longer decides (state-steamcmd-account)
		s.connected, s.ready, s.err = false, false, nil
		s.identity = s.account == "" ||
			s.account == "anonymous" && strings.Contains(low, "connecting anonymously") ||
			s.account != "anonymous" && strings.Contains(low, "logging in user '"+strings.ToLower(s.account)+"'")
	case strings.Contains(low, "waiting for user info"):
		step = "user"
	case strings.Contains(low, "waiting for client config"):
		step = "config"
	}
	if step != "" {
		s.pending = step
	}
	// Waiting for the Steam Mobile app's approval is part of the login step.
	confirming := s.pending == "login" && strings.Contains(low, "waiting for confirmation")
	if kind := steamLoginFailure(low, s.pending != ""); kind != "" {
		s.err = &DownloadError{Kind: kind, Line: line}
		s.pending, s.ready = "", false
		return true
	}
	if low == "ok" || (step != "" || confirming) && strings.HasSuffix(low, "ok") {
		pending := s.pending
		s.pending = ""
		switch pending {
		case "login":
			s.connected = s.identity
		case "user":
			s.ready = s.connected && s.err == nil
		}
		return pending != ""
	}
	// Another step starting ("Loading Steam API...") ends the wait for this one's OK; the
	// lines a login prints while it asks (Steam Guard's notes, a prompt) do not.
	if step == "" && !confirming && strings.HasSuffix(low, "...") {
		s.pending = ""
	}
	return step != "" || confirming
}

// steamLoginFailure is the kind of a login failure line, or "". A Steam Guard notice ("This
// account is protected by a Steam Guard mobile authenticator") is not one: only a refused
// code is.
func steamLoginFailure(low string, pending bool) string {
	switch {
	case strings.Contains(low, "invalid password") || strings.Contains(low, "invalidpassword"):
		return "password"
	case containsAny(low, "two-factor code mismatch", "twofactorcodemismatch", "logon denied", "invalidauthcode", "invalid auth code", "invalidloginauthcode", "invalid login auth code"),
		containsAny(low, "steam guard", "two-factor") && containsAny(low, "failed", "mismatch", "invalid", "denied", "error"):
		return "guard"
	case strings.Contains(low, "no connection") || strings.Contains(low, "timeout") || strings.Contains(low, "rate limit"):
		return "network"
	case strings.Contains(low, "failed") && (pending || low == "failed" || strings.HasPrefix(low, "failed (")):
		return "login"
	}
	return ""
}
