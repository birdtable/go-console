package uitest

import (
	"fmt"
	"os/exec"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// jobBasicAccounting is the information class of a job's counts, JobObjectBasicAccountingInformation.
const jobBasicAccounting = 1

// jobCounts is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobCounts struct {
	TotalUserTime, TotalKernelTime, ThisPeriodUserTime, ThisPeriodKernelTime       int64
	TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminatedProcesses uint32
}

// killOnClose is the limit of every program's job. x/sys takes the address of what a job call reads or writes as a
// uintptr, which a goroutine's stack moving leaves behind, so neither this nor group.counts is on a stack.
var killOnClose = windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
	BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
}

// group is the job object of a program at a pty: the program and what it starts. The job ends them when its last
// handle closes, so they end with the process that holds the pty too.
//
// A group is part of a Pty, which is on the heap.
type group struct {
	job    windows.Handle // 0 where there is none
	counts jobCounts      // what gone reads the job's counts into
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
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&killOnClose)), uint32(unsafe.Sizeof(killOnClose))); err != nil { //nolint:gosec // G103: the struct the call reads, a package variable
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

// gone says that no process of the job is left running, or that the job can't say.
func (g *group) gone() bool {
	if g.job == 0 {
		return true
	}
	err := windows.QueryInformationJobObject(g.job, jobBasicAccounting, uintptr(unsafe.Pointer(&g.counts)), uint32(unsafe.Sizeof(g.counts)), nil) //nolint:gosec // G103: the struct the call writes, on the heap with its Pty
	return err != nil || g.counts.ActiveProcesses == 0
}

// release closes the job, which ends what is still in it.
func (g *group) release() {
	if g.job != 0 {
		_ = windows.CloseHandle(g.job)
		g.job = 0
	}
}
