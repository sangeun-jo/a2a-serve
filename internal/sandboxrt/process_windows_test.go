// Copyright 2026 The A2A Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build windows

package sandboxrt

import (
	"bufio"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestCloseStopsChildProcesses checks that Close stops the processes the
// agent started, which Windows would otherwise leave running.
func TestCloseStopsChildProcesses(t *testing.T) {
	// The leader starts a child, reports its pid and runs on.
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$p = Start-Process -FilePath ping.exe -ArgumentList '-n','120','127.0.0.1' -WindowStyle Hidden -PassThru; "+
			"[Console]::Out.WriteLine($p.Id); [Console]::Out.Flush(); Start-Sleep -Seconds 120")
	rwc, err := startProcess(cmd, io.Discard)
	if err != nil {
		t.Fatalf("startProcess() error = %v", err)
	}
	line, err := bufio.NewReader(rwc).ReadString('\n')
	if err != nil {
		rwc.Close()
		t.Fatalf("reading the child pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		rwc.Close()
		t.Fatalf("parsing the child pid in %q: %v", line, err)
	}
	child, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		rwc.Close()
		t.Fatalf("opening the child process: %v", err)
	}
	defer windows.CloseHandle(child)
	t.Cleanup(func() { _ = windows.TerminateProcess(child, 1) })

	if err := rwc.Close(); err != nil {
		t.Logf("Close() error = %v", err) // the leader was killed, which may be reported
	}
	if ev, err := windows.WaitForSingleObject(child, 10_000); err != nil || ev != windows.WAIT_OBJECT_0 {
		t.Errorf("the child process %d still runs after Close (wait = %#x, %v)", pid, ev, err)
	}
}
