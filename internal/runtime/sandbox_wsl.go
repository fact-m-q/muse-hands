package runtime

import (
	"os"
	"strings"
)

// isWSL reports whether this Linux host is WSL. A variable so tests can pin it.
var isWSL = detectWSL

func detectWSL() bool {
	for _, p := range []string{"/proc/sys/fs/binfmt_misc/WSLInterop", "/run/WSL"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// wslBwrapArgs cuts a sandboxed command off from Windows on WSL. Without it,
// bwrap's read-only root still exposes the Windows drives under /mnt, and
// WSL interop lets the command run any Windows .exe as the Windows user,
// outside the sandbox. The args must come before the workspace bind, so a
// workspace under /mnt/c stays usable. Returns nil when not on WSL.
func wslBwrapArgs(statFn func(string) (os.FileInfo, error)) []string {
	if !isWSL() {
		return nil
	}
	if statFn == nil {
		statFn = os.Stat
	}
	args := []string{"--tmpfs", "/mnt", "--unsetenv", "WSL_INTEROP"}
	// /etc/resolv.conf is usually a symlink into /mnt/wsl: keep DNS working.
	if _, err := statFn("/mnt/wsl/resolv.conf"); err == nil {
		args = append(args, "--ro-bind", "/mnt/wsl/resolv.conf", "/mnt/wsl/resolv.conf")
	}
	// Interop sockets live under /run/WSL.
	if info, err := statFn("/run/WSL"); err == nil && info.IsDir() {
		args = append(args, "--tmpfs", "/run/WSL")
	}
	return args
}
