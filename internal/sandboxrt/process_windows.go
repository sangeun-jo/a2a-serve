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
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func configureProcessGroup(*exec.Cmd) {}

// processGroup is a job object holding the process and every process it
// starts. Windows has no process groups, and killing the process alone
// leaves its children running: claude-agent-acp, for one, runs a
// claude.exe per session, which would pile up each time the agent stops.
// The job kills its processes when its last handle closes, so they don't
// outlive a2a-serve either.
//
// The process joins the job right after it starts; a child it started
// before then stays out, which agents, slow to start, don't do.
type processGroup struct {
	mu  sync.Mutex
	job windows.Handle
}

func newProcessGroup(c *exec.Cmd) (*processGroup, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("creating a job object: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return nil, errors.Join(fmt.Errorf("configuring a job object: %w", err), windows.CloseHandle(job))
	}
	// os.Process keeps a handle to the process until Wait returns, so its
	// ID still names it.
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("opening the agent process: %w", err), windows.CloseHandle(job))
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return nil, errors.Join(fmt.Errorf("adding the agent process to a job object: %w", err), windows.CloseHandle(job))
	}
	return &processGroup{job: job}, nil
}

// terminate kills every process in the job: Windows has no signal which
// asks console processes without a console to exit.
func (g *processGroup) terminate() error { return g.kill() }

func (g *processGroup) kill() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job == 0 {
		return nil
	}
	return windows.TerminateJobObject(g.job, 1)
}

// close kills the processes left in the job and releases it.
func (g *processGroup) close() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job == 0 {
		return nil
	}
	err := windows.CloseHandle(g.job)
	g.job = 0
	return err
}
