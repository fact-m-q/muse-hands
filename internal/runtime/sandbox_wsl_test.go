package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func pinWSL(t *testing.T, on bool) {
	t.Helper()
	old := isWSL
	isWSL = func() bool { return on }
	t.Cleanup(func() { isWSL = old })
}

type fakeInfo struct{ dir bool }

func (f fakeInfo) Name() string       { return "" }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() os.FileMode  { return 0 }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.dir }
func (f fakeInfo) Sys() any           { return nil }

func TestWSLBwrapArgsOffWSL(t *testing.T) {
	pinWSL(t, false)
	if got := wslBwrapArgs(nil); got != nil {
		t.Fatalf("expected no args off WSL, got %q", got)
	}
}

func TestWSLBwrapArgsOnWSL(t *testing.T) {
	pinWSL(t, true)
	stat := func(p string) (os.FileInfo, error) {
		switch p {
		case "/mnt/wsl/resolv.conf":
			return fakeInfo{}, nil
		case "/run/WSL":
			return fakeInfo{dir: true}, nil
		}
		return nil, os.ErrNotExist
	}
	want := []string{
		"--tmpfs", "/mnt",
		"--unsetenv", "WSL_INTEROP",
		"--ro-bind", "/mnt/wsl/resolv.conf", "/mnt/wsl/resolv.conf",
		"--tmpfs", "/run/WSL",
	}
	if got := wslBwrapArgs(stat); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBuildBwrapArgsWSLBeforeWorkspaceBind(t *testing.T) {
	pinWSL(t, true)
	ws := filepath.Join(Canonical(t.TempDir()), "ws")
	args := buildBwrapArgs(ws, "", "", nil, "/bin/sh", []string{"-c", "true"})
	mnt, bind := -1, -1
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--tmpfs" && args[i+1] == "/mnt" && mnt == -1 {
			mnt = i
		}
		if args[i] == "--bind" && args[i+1] == ws && bind == -1 {
			bind = i
		}
	}
	if mnt == -1 || bind == -1 || mnt > bind {
		t.Fatalf("expected --tmpfs /mnt before --bind %s: %q", ws, args)
	}
}
