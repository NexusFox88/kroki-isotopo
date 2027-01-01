package main

import (
	"errors"
	"runtime"

	seccomp "github.com/elastic/go-seccomp-bpf"
	"golang.org/x/sys/unix"
)

// Run before reading any scene bytes. The renderer uses embedded fonts and
// inherited pipes. It has no reason to open a file or create a network socket.
func restrictWorker() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	calls := []string{
		"read", "write", "close", "fcntl", "fstat", "lseek", "ioctl",
		"epoll_create1", "epoll_ctl", "epoll_pwait", "eventfd2",
		"brk", "mmap", "madvise", "mprotect", "munmap", "mremap",
		"clone", "futex", "set_tid_address", "set_robust_list", "rseq",
		"getpid", "gettid", "tgkill", "sched_getaffinity", "sched_yield",
		"clock_gettime", "nanosleep", "clock_nanosleep", "gettimeofday",
		"rt_sigaction", "rt_sigprocmask", "rt_sigreturn", "sigaltstack",
		"getrandom", "exit", "exit_group",
	}
	switch runtime.GOARCH {
	case "amd64":
		calls = append(calls, "arch_prctl", "epoll_wait")
	case "arm64":
	default:
		return errors.New("unsupported Linux renderer architecture")
	}
	// A sync failure must be an error, never a positive thread ID mistaken
	// for success. Linux 5.7+ supports TSYNC_ESRCH.
	err := seccomp.LoadFilter(seccomp.Filter{
		NoNewPrivs: true,
		Flag:       seccomp.FilterFlagTSync | unix.SECCOMP_FILTER_FLAG_TSYNC_ESRCH,
		Policy: seccomp.Policy{
			DefaultAction: seccomp.ActionErrno,
			Syscalls:      []seccomp.SyscallGroup{{Action: seccomp.ActionAllow, Names: calls}},
		},
	})

	if err != nil {
		return err
	}
	// Check enforcement in the deployed binary, even when running with a
	// container runtime other than the one used in our tests.
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, 0)
	if err == nil {
		unix.Close(fd)
	}
	if err != unix.EPERM {
		return errors.New("worker socket restriction missing")
	}
	fd, err = unix.Open("/", unix.O_RDONLY, 0)
	if err == nil {
		unix.Close(fd)
	}
	if err != unix.EPERM {
		return errors.New("worker file restriction missing")
	}
	return nil
}
