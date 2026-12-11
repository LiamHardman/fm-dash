//go:build windows

package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

type procHandle struct {
	h   windows.Handle
	job windows.Handle
}

// processMemoryCounters mirrors PROCESS_MEMORY_COUNTERS_EX.
type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

var procGetProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// openProc opens the API process for memory queries. With capBytes > 0 it also puts the
// process in a job object whose per-process commit limit is capBytes: the closest Windows
// equivalent of a container memory limit (allocations past it fail, and the Go runtime dies).
func openProc(pid int, capBytes uint64) (*procHandle, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ|windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return nil, err
	}
	p := &procHandle{h: h}
	if capBytes > 0 {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return nil, fmt.Errorf("CreateJobObject: %w", err)
		}
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		info.ProcessMemoryLimit = uintptr(capBytes)
		if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			return nil, fmt.Errorf("SetInformationJobObject: %w", err)
		}
		if err := windows.AssignProcessToJobObject(job, h); err != nil {
			return nil, fmt.Errorf("AssignProcessToJobObject: %w", err)
		}
		p.job = job
	}
	return p, nil
}

func (p *procHandle) counters() (processMemoryCounters, error) {
	var c processMemoryCounters
	c.CB = uint32(unsafe.Sizeof(c))
	r, _, err := procGetProcessMemoryInfo.Call(uintptr(p.h), uintptr(unsafe.Pointer(&c)), uintptr(c.CB))
	if r == 0 {
		return c, err
	}
	return c, nil
}

// Mem returns the current working set and private (commit) bytes.
func (p *procHandle) Mem() (ws, priv uint64, err error) {
	c, err := p.counters()
	if err != nil {
		return 0, 0, err
	}
	return uint64(c.WorkingSetSize), uint64(c.PrivateUsage), nil
}

// PeakWS returns the OS-recorded peak working set for the process lifetime.
func (p *procHandle) PeakWS() (uint64, error) {
	c, err := p.counters()
	if err != nil {
		return 0, err
	}
	return uint64(c.PeakWorkingSetSize), nil
}

func (p *procHandle) Close() {
	if p.job != 0 {
		_ = windows.CloseHandle(p.job)
	}
	_ = windows.CloseHandle(p.h)
}

// Kill terminates the API. A process that hit the job's commit limit can wedge while
// printing its crash, and TerminateProcess alone may not reach it; terminating the job does.
func (p *procHandle) Kill() {
	if p.job != 0 {
		_ = windows.TerminateJobObject(p.job, 1)
	}
	_ = windows.TerminateProcess(p.h, 1)
}
