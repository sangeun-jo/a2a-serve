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

//go:build unix

package sandboxrt

import (
	"errors"
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the process in its own process group: agents
// are often wrapper scripts (npx) and start MCP servers which would
// otherwise outlive them.
func configureProcessGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// processGroup is the process group of a started command.
type processGroup struct{ pid int }

func newProcessGroup(c *exec.Cmd) (*processGroup, error) {
	return &processGroup{pid: c.Process.Pid}, nil
}

func (g *processGroup) terminate() error { return g.signal(syscall.SIGTERM) }

func (g *processGroup) kill() error { return g.signal(syscall.SIGKILL) }

func (g *processGroup) close() error { return nil }

// signal signals every process in the group. The group outlives its
// leader while any of its children run.
func (g *processGroup) signal(sig syscall.Signal) error {
	err := syscall.Kill(-g.pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}
