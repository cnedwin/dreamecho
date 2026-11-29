//go:build windows

package videoprobe

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"dreamecho.local/core/internal/asset/domain"
)

var videoKernel = syscall.NewLazyDLL("kernel32.dll")
var videoNT = syscall.NewLazyDLL("ntdll.dll")
var createVideoJob = videoKernel.NewProc("CreateJobObjectW")
var setVideoJob = videoKernel.NewProc("SetInformationJobObject")
var assignVideoJob = videoKernel.NewProc("AssignProcessToJobObject")
var openVideoProcess = videoKernel.NewProc("OpenProcess")
var closeVideoHandle = videoKernel.NewProc("CloseHandle")
var resumeVideoProcess = videoNT.NewProc("NtResumeProcess")

type videoBasicLimit struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}
type videoIOCounters struct{ ReadOperationCount, WriteOperationCount, OtherOperationCount, ReadTransferCount, WriteTransferCount, OtherTransferCount uint64 }
type videoExtendedLimit struct {
	Basic                 videoBasicLimit
	IO                    videoIOCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}
type boundedVideoOutput struct {
	value bytes.Buffer
	limit int
}

func (b *boundedVideoOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.value.Len() {
		return 0, io.ErrShortBuffer
	}
	return b.value.Write(p)
}
func platformVideoProbeSupported() bool {
	return createVideoJob.Find() == nil && setVideoJob.Find() == nil && assignVideoJob.Find() == nil && openVideoProcess.Find() == nil && closeVideoHandle.Find() == nil && resumeVideoProcess.Find() == nil
}

// Start suspended, attach hard limits before the decoder executes, then resume.
// The Job Object is closed on every path and kills the whole contained job.
func runBoundedVideoProbe(ctx context.Context, executable string, args []string, body []byte) ([]byte, error) {
	if ctx.Err() != nil || !platformVideoProbeSupported() {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	job, _, _ := createVideoJob.Call(0, 0)
	if job == 0 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	defer closeVideoHandle.Call(job)
	limits := videoExtendedLimit{Basic: videoBasicLimit{PerProcessUserTimeLimit: 10 * 10000000, PerJobUserTimeLimit: 10 * 10000000, LimitFlags: 0x00000002 | 0x00000004 | 0x00000008 | 0x00000100 | 0x00000200 | 0x00000400 | 0x00002000, ActiveProcessLimit: 1}, ProcessMemoryLimit: 256 * 1024 * 1024, JobMemoryLimit: 256 * 1024 * 1024}
	ok, _, _ := setVideoJob.Call(job, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	stdout, stderr := &boundedVideoOutput{limit: 65536}, &boundedVideoOutput{limit: 16384}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = filepath.Dir(executable)
	cmd.Stdin = bytes.NewReader(body)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "WINDIR=" + os.Getenv("WINDIR")}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000004 | 0x08000000}
	if e := cmd.Start(); e != nil {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	started := false
	defer func() {
		if !started {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	process, _, _ := openVideoProcess.Call(0x00000100|0x00000001|0x00000800, 0, uintptr(uint32(cmd.Process.Pid)))
	if process == 0 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	defer closeVideoHandle.Call(process)
	if ok, _, _ := assignVideoJob.Call(job, process); ok == 0 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	if status, _, _ := resumeVideoProcess.Call(process); status != 0 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	started = true
	if e := cmd.Wait(); e != nil || ctx.Err() != nil || stderr.value.Len() != 0 || stdout.value.Len() < 1 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	return bytes.Clone(stdout.value.Bytes()), nil
}
