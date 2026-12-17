package server

import (
	"os"
	"strings"
)

// childEnvAllowlist contains environment values needed by the running server or
// for basic child-process operation. Credentials and arbitrary host settings
// must be passed to a tool explicitly, not inherited from the operator's shell.
var childEnvAllowlist = map[string]bool{
	"PATH": true, "HOME": true, "TMPDIR": true, "TMP": true, "TEMP": true,
	"LANG": true, "LC_ALL": true, "LC_CTYPE": true, "TZ": true,
	"SSL_CERT_FILE": true, "SSL_CERT_DIR": true,
	"SYSTEMROOT": true, "WINDIR": true, "PATHEXT": true, "COMSPEC": true,
	"USERPROFILE": true, "APPDATA": true, "LOCALAPPDATA": true,
	"HEFESTO_NOTIFY_ALLOW_LOCAL": true,
	"HEFESTO_TOOL_RAG": true, "HEFESTO_TOOL_RAG_TOPK": true,
	"HEFESTO_TARGET_USER_AGENT": true, "HEFESTO_NOISE_PROFILE": true,
	"HEFESTO_TASK_BUDGET_TOKENS": true, "HEFESTO_TASK_BUDGET_TURNS": true,
	"HEFESTO_INTENT_BUDGET_TOKENS": true, "HEFESTO_INTENT_BUDGET_TURNS": true,
	"HEFESTO_UPDATE_CHECK": true, "HEFESTO_RSI_LESSONS": true,
	"HEFESTO_BTW_MAX_OUTPUT_TOKENS": true, "HEFESTO_UNTRUSTED_BOUNDARY": true,
}

// ScrubSecretEnv removes ambient variables once startup has read its
// configuration. Child processes inherit only the small runtime allowlist;
// credentials and arbitrary environment data require explicit tool config.
//
// It runs inside New, after both readers and before the MCP discovery goroutine
// and the task resume loop: both can spawn children, and resuming a task starts
// workers that run shells. Scrubbing in main after New returned left that window
// open.
func ScrubSecretEnv() {
	for _, entry := range os.Environ() {
		for i := 0; i < len(entry); i++ {
			if entry[i] == '=' {
				if !childEnvAllowlist[strings.ToUpper(entry[:i])] {
					_ = os.Unsetenv(entry[:i])
				}
				break
			}
		}
	}
}

// Option configures New. Options keep the test call sites unchanged: only the
// binary opts into scrubbing, because tests create several servers in one
// process and still need HEFESTO_PG_DSN on later calls.
type Option func(*Server)

// WithSecretScrub makes New drop the startup secrets after reading them, before
// the MCP discovery goroutine and the task resume loop can spawn children.
func WithSecretScrub() Option { return func(s *Server) { s.scrubSecrets = true } }
