package ptytest

import (
	"fmt"
	"os/exec"
	"time"
	"unsafe"

	"golang.org/x/sys/windows" //nolint:depguard // a job object holds the processes of a program where the system keeps it (arch.ports.24)
)

// jobBasicAccounting is the information class of a job's counts, JobObjectBasicAccountingInformation.
const jobBasicAccounting = 1

// jobCounts is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobCounts struct {
	TotalUserTime, TotalKernelTime, ThisPeriodUserTime, ThisPeriodKernelTime       int64
	TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminatedProcesses uint32
}

// group is the job object of a program at a terminal: the program and what it starts. The job ends them when its last
// handle closes, so they end with the process that holds the terminal too.
//
// x/sys takes the address of what a job call reads or writes as a uintptr, which a goroutine's stack moving leaves
// behind, so the calls are given fields of the group: it is part of a Terminal, which is on the heap.
type group struct {
	job    windows.Handle                               // 0 where there is none
	limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION // what adopt sets the job's limits from
	counts jobCounts                                    // what gone reads the job's counts into
}

// prepare changes nothing: the program is put in its job once it has started.
func (g *group) prepare(*exec.Cmd) {}

// adopt puts the program started with pid in a job of its own. The ConPTY starts it running, so a process it starts
// before this call returns is outside the job. A program that has exited, or is on its way out, needs no job.
func (g *group) adopt(_ *exec.Cmd, pid int) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("make the program's job object: %w", err)
	}
	g.limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&g.limits)), uint32(unsafe.Sizeof(g.limits))); err != nil { //nolint:gosec // G103: the struct the call reads, on the heap with its Terminal
		_ = windows.CloseHandle(job)
		return fmt.Errorf("set the program's job to end it on close: %w", err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid)) //nolint:gosec // a pid is a DWORD
	if err != nil {
		_ = windows.CloseHandle(job)
		return fmt.Errorf("open the program to put it in its job: %w", err)
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	if err = windows.AssignProcessToJobObject(job, proc); err != nil {
		_ = windows.CloseHandle(job)
		// Windows refuses a program that is exiting before it signals the exit, so the signal is waited for.
		if state, werr := windows.WaitForSingleObject(proc, uint32(closeWait/time.Millisecond)); werr == nil && state == windows.WAIT_OBJECT_0 {
			return nil
		}
		return fmt.Errorf("put the program in its job: %w", err)
	}
	g.job = job
	return nil
}

// kill ends every process of the job.
func (g *group) kill() {
	if g.job != 0 {
		_ = windows.TerminateJobObject(g.job, 1)
	}
}

// reap runs wait, which reaps the program. The job is held by a handle, which names no other.
func (g *group) reap(wait func() error) error { return wait() }

// settle waits until no process of the job is left running, or late.
func (g *group) settle(late <-chan time.Time) {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !g.gone() {
		select {
		case <-tick.C:
		case <-late:
			return
		}
	}
}

// gone says that no process of the job is left running, or that the job can't say.
func (g *group) gone() bool {
	if g.job == 0 {
		return true
	}
	err := windows.QueryInformationJobObject(g.job, jobBasicAccounting, uintptr(unsafe.Pointer(&g.counts)), uint32(unsafe.Sizeof(g.counts)), nil) //nolint:gosec // G103: the struct the call writes, on the heap with its Terminal
	return err != nil || g.counts.ActiveProcesses == 0
}

// release closes the job, which ends what is still in it.
func (g *group) release() {
	if g.job != 0 {
		_ = windows.CloseHandle(g.job)
		g.job = 0
	}
}
