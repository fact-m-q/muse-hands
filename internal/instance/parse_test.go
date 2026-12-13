package instance

import "testing"

func TestParseTasklistCSV(t *testing.T) {
	csvHit := "\"gemini-hands-windows-x86_64.exe\",\"4321\",\"Console\",\"1\",\"18,432 K\"\r\n"
	name, ok := parseTasklistCSV(csvHit, 4321)
	if !ok || name != "gemini-hands-windows-x86_64.exe" {
		t.Fatalf("got (%q, %v), want gemini-hands-windows-x86_64.exe", name, ok)
	}
	// Prefix PID (e.g. 43 vs 4321) must not falsely match.
	if _, ok := parseTasklistCSV(csvHit, 43); ok {
		t.Fatal("prefix PID 43 should not match 4321")
	}
	// Localized "no tasks" output (English and Chinese) must return false.
	for _, miss := range []string{
		"INFO: No tasks are running which match the specified criteria.\r\n",
		"信息: 没有运行的任务匹配指定标准。\r\n",
	} {
		if _, ok := parseTasklistCSV(miss, 1); ok {
			t.Fatalf("expected miss for %q", miss)
		}
	}
}

func TestParseNetstatListenerPID(t *testing.T) {
	sample := `
Active Connections

  Proto  Local Address          Foreign Address        State           PID
  TCP    127.0.0.1:76760        0.0.0.0:0              LISTENING       1111
  TCP    127.0.0.1:7676         127.0.0.1:52341        ESTABLISHED     2222
  TCP    127.0.0.1:7676         0.0.0.0:0              LISTENING       3333
  TCP    [::1]:8080             [::]:0                 LISTENING       4444
`
	if got := parseNetstatListenerPID(sample, 7676); got != 3333 {
		t.Fatalf("port 7676 PID = %d, want 3333", got)
	}
	if got := parseNetstatListenerPID(sample, 8080); got != 4444 {
		t.Fatalf("port 8080 PID = %d, want 4444", got)
	}
	if got := parseNetstatListenerPID(sample, 9999); got != 0 {
		t.Fatalf("port 9999 PID = %d, want 0", got)
	}
}
