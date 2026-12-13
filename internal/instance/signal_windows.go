//go:build windows

package instance

import (
	"os"
	"os/exec"
	"strconv"
)

const (
	sigTerm = 15
	sigKill = 9
)

func signalPID(pid int, sig int) error {
	if pid <= 0 {
		return os.ErrInvalid
	}
	if sig == 0 {
		out, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH").Output()
		if err != nil {
			return err
		}
		if _, ok := parseTasklistCSV(string(out), pid); !ok {
			return os.ErrNotExist
		}
		return nil
	}
	return exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/F").Run()
}

func processCommand(pid int) string {
	if pid <= 0 {
		return ""
	}
	out, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH").Output()
	if err != nil {
		return ""
	}
	name, _ := parseTasklistCSV(string(out), pid)
	return name
}

func listenerPID(port int) int {
	if port <= 0 {
		return 0
	}
	out, err := exec.Command("netstat", "-ano", "-p", "tcp").Output()
	if err != nil {
		return 0
	}
	return parseNetstatListenerPID(string(out), port)
}
