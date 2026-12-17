package server

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Child processes get only the documented environment allowlist, not
// credentials or arbitrary values from the operator's shell.
func TestScrubSecretEnvHidesSecretsFromChildren(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh in PATH")
	}
	for _, k := range []string{"HEFESTO_PG_DSN", "HEFESTO_SECRET_KEY", "ANTHROPIC_API_KEY", "OPENAI_API_KEY", "AWS_SECRET_ACCESS_KEY", "GITHUB_TOKEN"} {
		t.Setenv(k, "leak-"+k)
	}
	t.Setenv("HEFESTO_NOTIFY_ALLOW_LOCAL", "1")
	t.Setenv("HEFESTO_SCRUB_KEEP", "kept")

	ScrubSecretEnv()

	out, err := exec.Command(sh, "-c", "env").Output()
	if err != nil {
		t.Fatal(err)
	}
	env := "\n" + string(out)
	for _, k := range []string{"HEFESTO_PG_DSN", "HEFESTO_SECRET_KEY", "ANTHROPIC_API_KEY", "OPENAI_API_KEY", "AWS_SECRET_ACCESS_KEY", "GITHUB_TOKEN", "HEFESTO_SCRUB_KEEP"} {
		if strings.Contains(env, "\n"+k+"=") {
			t.Errorf("%s unexpectedly reaches child processes", k)
		}
	}
	if !strings.Contains(env, "\nHEFESTO_NOTIFY_ALLOW_LOCAL=1\n") {
		t.Errorf("allowlisted runtime configuration did not reach the child process")
	}
	if path := os.Getenv("PATH"); path != "" && !strings.Contains(env, "\nPATH="+path+"\n") {
		t.Errorf("PATH did not reach the child process")
	}
}

// New must apply the options it receives. An earlier version accepted
// ...Option and never called them, so the binary kept the secrets in the
// environment while the unit test above still passed.
func TestNewAppliesSecretScrubOption(t *testing.T) {
	// t.Setenv restores these after the test; New scrubs ambient state for the
	// rest of this process.
	if dsn := os.Getenv("HEFESTO_PG_DSN"); dsn != "" {
		t.Setenv("HEFESTO_PG_DSN", dsn)
	}
	t.Setenv("HEFESTO_SECRET_KEY", os.Getenv("HEFESTO_SECRET_KEY"))
	t.Setenv("ANTHROPIC_API_KEY", "scrub-probe")
	t.Setenv("OPENAI_API_KEY", "scrub-probe")

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("no manager: %v", err)
	}
	t.Cleanup(func() { m.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir(), WithSecretScrub())

	if os.Getenv("ANTHROPIC_API_KEY") != "" || os.Getenv("OPENAI_API_KEY") != "" {
		t.Fatal("New did not apply WithSecretScrub: the secrets are still in the environment")
	}
}
