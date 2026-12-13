package runtime

import (
	"os"
	"strings"
)

// realHomeHidePath is the real home directory to cover when secret hiding is
// on. It returns false when covering that directory would also cover the
// workspace: the workspace is the home, or the workspace is an ancestor of
// the home. A workspace nested inside the home still hides, and the caller
// re-exposes the workspace afterwards.
func realHomeHidePath(workspace, realHome string) (string, bool) {
	raw := strings.TrimSpace(realHome)
	if raw == "" || raw == "/" || raw == "." {
		return "", false
	}
	home := Canonical(raw)
	if home == "" || home == "/" || home == "." {
		return "", false
	}
	ws := Canonical(workspace)
	if ws == home || Within(home, ws) {
		return "", false
	}
	return home, true
}

// bwrapHiddenHome is the home directory bubblewrap should treat as covered.
// A home under /mnt on WSL is already covered by the /mnt tmpfs, so it is
// returned without a second tmpfs. Other homes are returned only when the
// directory exists, because --tmpfs on a missing path fails the command.
func bwrapHiddenHome(workspace, realHome string) string {
	home, ok := realHomeHidePath(workspace, realHome)
	if !ok {
		return ""
	}
	if homeCoveredByWSLMnt(home) {
		return home
	}
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return ""
	}
	return home
}

func homeCoveredByWSLMnt(home string) bool {
	if home == "" || !isWSL() {
		return false
	}
	return home == "/mnt" || Within(home, "/mnt")
}

// coveredByHiddenHome reports whether path is inside the covered home and
// outside the workspace. Those paths are already empty after the home (or
// WSL /mnt) tmpfs, so a later mask would only recreate the directory name.
func coveredByHiddenHome(path, home, workspace string) bool {
	if home == "" {
		return false
	}
	p := Canonical(path)
	if p == "" || (p != home && !Within(p, home)) {
		return false
	}
	ws := Canonical(workspace)
	if p == ws || Within(p, ws) {
		return false
	}
	return true
}

// toolchainPathVisible reports whether a host toolchain directory can still
// be named in the environment. When the real home is covered, directories
// under it are visible only if they are the workspace, inside it, or under
// an explicit read-only allowance.
func toolchainPathVisible(path, workspace, realHome string, hideHome bool, extraRO []string) bool {
	if !hideHome {
		return true
	}
	home, hidden := realHomeHidePath(workspace, realHome)
	if !hidden {
		return true
	}
	c := Canonical(path)
	if c == "" {
		return false
	}
	if c != home && !Within(c, home) {
		return true
	}
	ws := Canonical(workspace)
	if c == ws || Within(c, ws) {
		return true
	}
	for _, ro := range extraRO {
		r := Canonical(strings.TrimSpace(ro))
		if r == "" || r == "/" {
			continue
		}
		if c == r || Within(c, r) {
			return true
		}
	}
	return false
}

// secretLikeEnvName reports whether an inherited environment variable name
// looks like an API key, token, password, or other secret.
//
// The name is compared case-insensitively and split on "_". It matches when
// any segment is exactly PASS or PWD (the names PWD and OLDPWD themselves
// never match), when any segment is or ends with SECRET, SECRETS, TOKEN,
// TOKENS, PASSWORD, PASSWD, APIKEY, APIKEYS, CREDENTIAL, or CREDENTIALS, or
// when two neighboring segments are API+KEY/KEYS, ACCESS+KEY/KEYS,
// PRIVATE+KEY/KEYS, ACCESS/SESSION/AUTH+TOKEN/TOKENS, or CLIENT+SECRET/SECRETS.
// Values are not inspected. A segment such as TOKENIZERS does not match TOKEN.
func secretLikeEnvName(name string) bool {
	if name == "" {
		return false
	}
	upper := strings.ToUpper(name)
	switch upper {
	case "PWD", "OLDPWD":
		return false
	}
	var parts []string
	for _, seg := range strings.Split(upper, "_") {
		if seg != "" {
			parts = append(parts, seg)
		}
	}
	if len(parts) == 0 {
		return false
	}
	for _, seg := range parts {
		if secretEnvSegment(seg) {
			return true
		}
	}
	for i := 0; i+1 < len(parts); i++ {
		if secretEnvPair(parts[i], parts[i+1]) {
			return true
		}
	}
	return false
}

func secretEnvSegment(seg string) bool {
	switch seg {
	case "SECRET", "SECRETS", "TOKEN", "TOKENS", "PASSWORD", "PASSWD", "PASS",
		"CREDENTIAL", "CREDENTIALS", "APIKEY", "APIKEYS", "PWD":
		return true
	}
	for _, kw := range []string{
		"CREDENTIALS", "CREDENTIAL",
		"APIKEYS", "APIKEY",
		"PASSWORD", "PASSWD",
		"SECRETS", "SECRET",
		"TOKENS", "TOKEN",
	} {
		if len(seg) > len(kw) && strings.HasSuffix(seg, kw) {
			return true
		}
	}
	return false
}

func secretEnvPair(a, b string) bool {
	switch a {
	case "API":
		return b == "KEY" || b == "KEYS"
	case "ACCESS":
		return b == "KEY" || b == "KEYS" || b == "TOKEN" || b == "TOKENS"
	case "PRIVATE":
		return b == "KEY" || b == "KEYS"
	case "SESSION", "AUTH":
		return b == "TOKEN" || b == "TOKENS"
	case "CLIENT":
		return b == "SECRET" || b == "SECRETS"
	default:
		return false
	}
}
