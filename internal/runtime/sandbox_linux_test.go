//go:build linux

package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luckfu/gemini-hands/internal/guard"
)

func TestLinuxBwrapDisableEnvAndSetter(t *testing.T) {
	ws := t.TempDir()
	rt := New(1000, ws)
	rt.SetSandbox(false)
	if rt.SandboxActive() || rt.SandboxMode() != "none" {
		t.Fatalf("SetSandbox(false) failed: active=%v mode=%q", rt.SandboxActive(), rt.SandboxMode())
	}

	t.Setenv("GEMINI_HANDS_NO_SANDBOX", "1")
	rtEnv := New(1000, ws)
	if rtEnv.SandboxActive() || rtEnv.SandboxMode() != "none" {
		t.Fatalf("GEMINI_HANDS_NO_SANDBOX=1 should disable sandbox: active=%v mode=%q", rtEnv.SandboxActive(), rtEnv.SandboxMode())
	}
}

func TestLinuxBwrapOrFallbackBehavior(t *testing.T) {
	ws := Canonical(t.TempDir())
	secretDir := Canonical(t.TempDir())
	secretFile := filepath.Join(secretDir, "token.txt")
	if err := os.WriteFile(secretFile, []byte("SECRET_123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEMINI_HANDS_HOME", secretDir)

	rt := New(5000, ws)
	t.Cleanup(func() { rt.KillAll() })
	session := rt.Session("linux-test")

	if rt.SandboxActive() {
		if rt.SandboxMode() != "bwrap" {
			t.Fatalf("expected bwrap mode, got %q", rt.SandboxMode())
		}
		out, err := RunCommand(rt, session, "mkdir -p sub && echo ok > sub/a && rm -rf sub", false, 5000, false)
		if err != nil || !strings.Contains(out, "code 0") {
			t.Fatalf("workspace rm -rf failed under bwrap: out=%q err=%v", out, err)
		}
		tmpOut, err := RunCommand(rt, session, "echo virt > /tmp/bwrap_probe && cat /tmp/bwrap_probe", false, 5000, false)
		if err != nil || !strings.Contains(tmpOut, "virt") {
			t.Fatalf("virtual /tmp failed under bwrap: out=%q err=%v", tmpOut, err)
		}
		if _, statErr := os.Stat("/tmp/bwrap_probe"); !os.IsNotExist(statErr) {
			t.Fatalf("virtual /tmp leaked to host /tmp")
		}
		secOut, err := RunCommand(rt, session, "cat '"+strings.ReplaceAll(secretFile, "'", `'\''`)+"'", false, 5000, false)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(secOut, "SECRET_123") {
			t.Fatalf("sensitive file readable under bwrap: %q", secOut)
		}
		return
	}

	if rt.SandboxMode() != "none" {
		t.Fatalf("expected none mode on fallback, got %q", rt.SandboxMode())
	}
	if err := guard.Refuse("rm -rf /", false, ws); err == nil {
		t.Fatal("expected static guard to refuse rm -rf / on fallback")
	}
}

func TestLinuxBwrapSSHConfigOnlyVirtualHomeAndSandboxRO(t *testing.T) {
	if usableBwrapPath() == "" {
		t.Skip("bwrap unavailable")
	}
	home := Canonical(t.TempDir())
	ws := Canonical(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_HANDS_HOME", "")
	t.Setenv("GEMINI_SPACE_HOME", "")

	sshDir := filepath.Join(home, ".ssh")
	gnupg := filepath.Join(home, ".gnupg")
	docsDir := filepath.Join(home, "Documents")
	customRO := filepath.Join(home, ".myapp")
	for _, dir := range []string{sshDir, gnupg, docsDir, customRO} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	configPath := filepath.Join(sshDir, "config")
	keyPath := filepath.Join(sshDir, "id_rsa")
	knownPath := filepath.Join(sshDir, "known_hosts")
	docsSecret := filepath.Join(docsDir, "doc.txt")
	customFile := filepath.Join(customRO, "cfg.ini")
	configBody := "Host 6000D\n  HostName 127.0.0.1\n  User tester\n"
	for _, item := range []struct{ p, c string }{
		{configPath, configBody},
		{keyPath, "PRIVATE-KEY\n"},
		{knownPath, "known\n"},
		{filepath.Join(gnupg, "secret"), "SECRET_GPG\n"},
		{docsSecret, "SECRET_DOC\n"},
		{customFile, "CUSTOM_RO\n"},
	} {
		if err := os.WriteFile(item.p, []byte(item.c), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	rt := New(5000, ws)
	rt.SetSandboxReadOnly([]string{customRO})
	t.Cleanup(func() { rt.KillAll() })
	if !rt.SandboxActive() || rt.SandboxMode() != "bwrap" {
		t.Fatalf("expected active bwrap, active=%v mode=%q", rt.SandboxActive(), rt.SandboxMode())
	}
	session := rt.Session("ssh-a1")
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	readCmd := strings.Join([]string{
		"mkdir -p \"$HOME/.app\" && echo wrote > \"$HOME/.app/f\" && cat \"$HOME/.app/f\"",
		"cat " + q(configPath),
		"cat " + q(knownPath),
		"cat " + q(customFile),
		"cat " + q(keyPath) + " || echo KEY_HIDDEN",
		"cat " + q(filepath.Join(gnupg, "secret")) + " || echo GPG_HIDDEN",
		"cat " + q(docsSecret) + " || echo DOC_HIDDEN",
	}, " ; ")
	out, err := RunCommand(rt, session, readCmd, false, 5000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"wrote", "Host 6000D", "known", "CUSTOM_RO", "KEY_HIDDEN", "GPG_HIDDEN", "DOC_HIDDEN"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"PRIVATE-KEY", "SECRET_GPG", "SECRET_DOC"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("forbidden secret %q leaked:\n%s", forbidden, out)
		}
	}

	writeCmd := strings.Join([]string{
		"echo hack >> " + q(configPath) + " && echo WRITE_OK || echo WRITE_FAIL",
		"echo new > " + q(filepath.Join(sshDir, "evil")) + " && echo CREATE_OK || echo CREATE_FAIL",
		"echo bad >> " + q(customFile) + " && echo RO_OK || echo RO_FAIL",
		"echo note > " + q(filepath.Join(ws, "note.txt")) + " && echo WS_OK || echo WS_FAIL",
	}, " ; ")
	writeOut, err := RunCommand(rt, session, writeCmd, false, 5000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"WRITE_FAIL", "RO_FAIL", "WS_OK"} {
		if !strings.Contains(writeOut, want) {
			t.Fatalf("missing %q in write check:\n%s", want, writeOut)
		}
	}
	// The .ssh mask is a tmpfs, so a new file can appear inside the sandbox.
	// It must not be created on the host.
	if !strings.Contains(writeOut, "CREATE_OK") && !strings.Contains(writeOut, "CREATE_FAIL") {
		t.Fatalf("missing ssh create result:\n%s", writeOut)
	}
	if _, statErr := os.Stat(filepath.Join(sshDir, "evil")); !os.IsNotExist(statErr) {
		t.Fatalf("host ssh directory gained a file from the sandbox: %v", statErr)
	}
	if _, lookErr := exec.LookPath("ssh"); lookErr == nil {
		sshOut, err := RunCommand(rt, session, "ssh -G -F "+q(configPath)+" 6000D", false, 5000, false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sshOut, "hostname 127.0.0.1") {
			t.Fatalf("ssh -G did not see the Host alias:\n%s", sshOut)
		}
	}
}

func TestLinuxBwrapHideSecretsDefaultOff(t *testing.T) {
	if usableBwrapPath() == "" {
		t.Skip("bwrap unavailable")
	}
	home, ws := linuxHideSecretsLayout(t)
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_HANDS_HOME", "")
	t.Setenv("GEMINI_SPACE_HOME", "")
	t.Setenv("GEMINI_HANDS_SANDBOX_HIDE_SECRETS", "")
	t.Setenv("OPENAI_API_KEY", "sk-test-secret-value")
	t.Setenv("GITHUB_TOKEN", "ghp_test")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent.sock")
	t.Setenv("TOKENIZERS_PARALLELISM", "false")
	t.Setenv("USER", "tester")

	rt := New(5000, ws)
	t.Cleanup(func() { rt.KillAll() })
	if rt.SandboxHideSecrets() {
		t.Fatal("secret hiding should stay off by default")
	}
	if !rt.SandboxActive() {
		t.Fatal("expected an active bwrap sandbox")
	}
	out, err := RunCommand(rt, rt.Session("default-off"), linuxHideSecretsProbe(t, ws, home), false, 5000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"WS_OK", "CONFIG_TOKEN_XYZ", "sk-test-secret-value", "ghp_test", "/tmp/agent.sock", "false", "USER_KEPT", "PATH_KEPT"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q while secret hiding is off:\n%s", want, out)
		}
	}
}

func TestLinuxBwrapHideSecretsWorkspaceOutsideHome(t *testing.T) {
	if usableBwrapPath() == "" {
		t.Skip("bwrap unavailable")
	}
	home, ws := linuxHideSecretsLayout(t)
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_HANDS_HOME", "")
	t.Setenv("GEMINI_SPACE_HOME", "")
	t.Setenv("OPENAI_API_KEY", "sk-test-secret-value")
	t.Setenv("GITHUB_TOKEN", "ghp_test")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent.sock")
	t.Setenv("TOKENIZERS_PARALLELISM", "false")
	t.Setenv("USER", "tester")

	rt := New(5000, ws)
	rt.SetSandboxHideSecrets(true)
	t.Cleanup(func() { rt.KillAll() })
	out, err := RunCommand(rt, rt.Session("hide-out"), linuxHideSecretsProbe(t, ws, home), false, 5000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"WS_OK", "TOKEN_HIDDEN", "API_HIDDEN", "GH_HIDDEN", "/tmp/agent.sock", "false", "USER_KEPT", "PATH_KEPT"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"CONFIG_TOKEN_XYZ", "sk-test-secret-value", "ghp_test"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("secret %q leaked:\n%s", forbidden, out)
		}
	}
}

func TestLinuxBwrapHideSecretsWorkspaceInsideHome(t *testing.T) {
	if usableBwrapPath() == "" {
		t.Skip("bwrap unavailable")
	}
	home := linuxHideSecretsHome(t)
	ws := filepath.Join(home, "proj")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "note.txt"), []byte("PROJECT_NOTE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	roFile := filepath.Join(home, ".myapp", "cfg.ini")
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_HANDS_HOME", "")
	t.Setenv("GEMINI_SPACE_HOME", "")
	t.Setenv("OPENAI_API_KEY", "sk-test-secret-value")

	rt := New(5000, ws)
	rt.SetSandboxHideSecrets(true)
	rt.SetSandboxReadOnly([]string{filepath.Dir(roFile)})
	t.Cleanup(func() { rt.KillAll() })
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	token := filepath.Join(home, ".config", "app", "token")
	key := filepath.Join(home, ".ssh", "id_rsa")
	cfg := filepath.Join(home, ".ssh", "config")
	cmd := strings.Join([]string{
		"cat " + q(filepath.Join(ws, "note.txt")),
		"echo more > " + q(filepath.Join(ws, "extra.txt")) + " && echo WS_WRITE_OK || echo WS_WRITE_FAIL",
		"mkdir -p \"$HOME/.app\" && echo virt > \"$HOME/.app/f\" && cat \"$HOME/.app/f\"",
		"cat " + q(cfg) + " && echo REAL_SSH_OK || echo REAL_SSH_FAIL",
		"cat \"$HOME/.ssh/config\" && echo VIRT_SSH_OK || echo VIRT_SSH_FAIL",
		"cat " + q(key) + " || echo KEY_HIDDEN",
		"cat " + q(token) + " || echo TOKEN_HIDDEN",
		"cat " + q(roFile),
		"echo hack >> " + q(roFile) + " && echo RO_WRITE_OK || echo RO_WRITE_FAIL",
		"echo hack >> " + q(cfg) + " && echo SSH_WRITE_OK || echo SSH_WRITE_FAIL",
		"printenv OPENAI_API_KEY || echo API_HIDDEN",
	}, " ; ")
	before, err := os.ReadFile(token)
	if err != nil {
		t.Fatal(err)
	}
	out, err := RunCommand(rt, rt.Session("hide-in"), cmd, false, 5000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"PROJECT_NOTE", "WS_WRITE_OK", "virt", "Host demo", "REAL_SSH_OK", "VIRT_SSH_OK", "KEY_HIDDEN", "TOKEN_HIDDEN", "CUSTOM_RO", "RO_WRITE_FAIL", "SSH_WRITE_FAIL", "API_HIDDEN"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"CONFIG_TOKEN_XYZ", "PRIVATE-KEY", "sk-test-secret-value"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("secret %q leaked:\n%s", forbidden, out)
		}
	}
	after, err := os.ReadFile(token)
	if err != nil || string(after) != string(before) {
		t.Fatalf("host token changed: %q err=%v", after, err)
	}
	if _, err := os.Stat(filepath.Join(ws, "extra.txt")); err != nil {
		t.Fatalf("workspace write did not land on the host: %v", err)
	}
}

func TestLinuxBwrapHideSecretsWorkspaceIsHome(t *testing.T) {
	if usableBwrapPath() == "" {
		t.Skip("bwrap unavailable")
	}
	home := linuxHideSecretsHome(t)
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_HANDS_HOME", "")
	t.Setenv("GEMINI_SPACE_HOME", "")
	t.Setenv("OPENAI_API_KEY", "sk-test-secret-value")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent.sock")

	rt := New(5000, home)
	rt.SetSandboxHideSecrets(true)
	t.Cleanup(func() { rt.KillAll() })
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	token := filepath.Join(home, ".config", "app", "token")
	note := filepath.Join(home, "note.txt")
	if err := os.WriteFile(note, []byte("HOME_NOTE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := strings.Join([]string{
		"cat " + q(note),
		"echo more > " + q(filepath.Join(home, "extra.txt")) + " && echo WS_WRITE_OK || echo WS_WRITE_FAIL",
		"cat " + q(token),
		"printenv OPENAI_API_KEY || echo API_HIDDEN",
		"printenv SSH_AUTH_SOCK",
	}, " ; ")
	out, err := RunCommand(rt, rt.Session("hide-home-ws"), cmd, false, 5000, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"HOME_NOTE", "WS_WRITE_OK", "CONFIG_TOKEN_XYZ", "API_HIDDEN", "/tmp/agent.sock"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q when workspace is the home:\n%s", want, out)
		}
	}
	if strings.Contains(out, "sk-test-secret-value") {
		t.Fatalf("API key leaked even though the home is the workspace:\n%s", out)
	}
}

func linuxHideSecretsHome(t *testing.T) string {
	t.Helper()
	base, err := os.MkdirTemp("/var/tmp", "gh-home-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	home := filepath.Join(base, "home")
	for _, dir := range []string{
		filepath.Join(home, ".config", "app"),
		filepath.Join(home, ".ssh"),
		filepath.Join(home, ".myapp"),
		filepath.Join(home, "go"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(home, ".config", "app", "token"): "CONFIG_TOKEN_XYZ\n",
		filepath.Join(home, ".ssh", "config"):          "Host demo\n  HostName 127.0.0.1\n",
		filepath.Join(home, ".ssh", "known_hosts"):     "known\n",
		filepath.Join(home, ".ssh", "id_rsa"):          "PRIVATE-KEY\n",
		filepath.Join(home, ".myapp", "cfg.ini"):       "CUSTOM_RO\n",
		filepath.Join(home, ".gitconfig"):              "[user]\n\tname = Ada\n",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Canonical(home)
}

func linuxHideSecretsLayout(t *testing.T) (home, ws string) {
	t.Helper()
	home = linuxHideSecretsHome(t)
	wsRaw, err := os.MkdirTemp("/var/tmp", "gh-ws-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(wsRaw) })
	return home, Canonical(wsRaw)
}

func linuxHideSecretsProbe(t *testing.T, ws, home string) string {
	t.Helper()
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	token := filepath.Join(home, ".config", "app", "token")
	return strings.Join([]string{
		"echo hi > " + q(filepath.Join(ws, "note.txt")) + " && echo WS_OK || echo WS_FAIL",
		"cat " + q(token) + " || echo TOKEN_HIDDEN",
		"printenv OPENAI_API_KEY || echo API_HIDDEN",
		"printenv GITHUB_TOKEN || echo GH_HIDDEN",
		"printenv SSH_AUTH_SOCK || echo SOCK_MISSING",
		"printenv TOKENIZERS_PARALLELISM || echo TOK_MISSING",
		"printenv USER >/dev/null && echo USER_KEPT || echo USER_MISSING",
		"printenv PATH >/dev/null && echo PATH_KEPT || echo PATH_MISSING",
	}, " ; ")
}
