package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFile(t *testing.T) {
	t.Setenv("GEMINI_HANDS_HOME", t.TempDir())
	_, err := Load()
	if err != ErrNotFound {
		t.Fatalf("got %v", err)
	}
}

func TestParseWorkspaceAndRejectBadPort(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GEMINI_HANDS_HOME", home)
	t.Setenv("HOME", home)
	cfg, err := Parse([]byte(`{"connect":"local","workspace":"~","listenPort":7676,"holdMs":45000}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workspace != home {
		t.Fatalf("workspace %s, want %s", cfg.Workspace, home)
	}
	if _, err := Parse([]byte(`{"listenPort":0}`)); err == nil {
		t.Fatal("port 0 should fail")
	}
	if _, err := Parse([]byte(`{"connect":"public"}`)); err == nil {
		t.Fatal("public mode without a URL should fail")
	}
}

func TestDefaultsUseHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workspace != home || cfg.ListenPort != DefaultPort || cfg.HoldMs != DefaultHold {
		t.Fatalf("%+v", cfg)
	}
	if _, err := os.Stat(filepath.Join(home, "missing")); !os.IsNotExist(err) && err != nil {
		t.Fatal(err)
	}
}

func TestExpandWorkspaceWindowsEnvQuotesAndDollarDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	gotPercent, err := ExpandWorkspace(`%USERPROFILE%/Desktop`)
	if err != nil {
		t.Fatalf("ExpandWorkspace percent var failed: %v", err)
	}
	if gotPercent != filepath.Join(home, "Desktop") {
		t.Fatalf("got %q, want %q", gotPercent, filepath.Join(home, "Desktop"))
	}

	gotQuoted, err := ExpandWorkspace(`"` + filepath.Join(home, "work") + `"`)
	if err != nil {
		t.Fatalf("ExpandWorkspace quoted path failed: %v", err)
	}
	if gotQuoted != filepath.Join(home, "work") {
		t.Fatalf("got %q, want %q", gotQuoted, filepath.Join(home, "work"))
	}

	// Unset $variables must stay intact so folders like $shared or C$ are not corrupted.
	dollarDir := filepath.Join(home, "$shared_unset_dir")
	gotDollar, err := ExpandWorkspace(dollarDir)
	if err != nil {
		t.Fatalf("ExpandWorkspace dollar dir failed: %v", err)
	}
	if gotDollar != dollarDir {
		t.Fatalf("dollar dir corrupted: got %q, want %q", gotDollar, dollarDir)
	}
}
