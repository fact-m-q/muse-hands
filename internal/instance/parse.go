package instance

import (
	"encoding/csv"
	"strconv"
	"strings"
)

// parseTasklistCSV extracts the executable image name for pid from
// `tasklist /FI "PID eq <pid>" /FO CSV /NH` output across any Windows locale.
func parseTasklistCSV(out string, pid int) (string, bool) {
	if pid <= 0 {
		return "", false
	}
	wantPID := strconv.Itoa(pid)
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || line[0] != '"' {
			continue
		}
		r := csv.NewReader(strings.NewReader(line))
		r.FieldsPerRecord = -1
		record, err := r.Read()
		if err != nil || len(record) < 2 {
			continue
		}
		if strings.TrimSpace(record[1]) == wantPID {
			return strings.TrimSpace(record[0]), true
		}
	}
	return "", false
}

// parseNetstatListenerPID extracts the owning PID of a TCP LISTENING socket on port
// from Windows `netstat -ano -p tcp` output.
func parseNetstatListenerPID(out string, port int) int {
	if port <= 0 {
		return 0
	}
	wantSuffix := ":" + strconv.Itoa(port)
	for _, rawLine := range strings.Split(out, "\n") {
		fields := strings.Fields(rawLine)
		if len(fields) < 5 {
			continue
		}
		if !strings.EqualFold(fields[0], "TCP") {
			continue
		}
		localAddr := fields[1]
		state := fields[3]
		pidStr := fields[4]
		if !strings.EqualFold(state, "LISTENING") {
			continue
		}
		if !hasExactPortSuffix(localAddr, wantSuffix) {
			continue
		}
		if pid, err := strconv.Atoi(pidStr); err == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

func hasExactPortSuffix(addr, suffix string) bool {
	if !strings.HasSuffix(addr, suffix) {
		return false
	}
	prefix := addr[:len(addr)-len(suffix)]
	return prefix != ""
}
