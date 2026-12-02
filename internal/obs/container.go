/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package obs

import (
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
)

// The files of the cgroup of the machine that hold the limits of the container.
//
// The layout is the one of the kernel of Linux: the second version of the cgroup
// keeps the limits in one file at the root of the group, and the first version
// keeps them in one directory per controller. The other systems of the machine -
// Windows and the various systems of BSD - hold no such file, and the readers
// below answer with nothing on them, which is the whole of the behaviour there:
// a process that runs on a machine of its own is limited by the machine, and the
// runtime of Go reads the machine already.
//
// Source: github.com/uber-go/automaxprocs, github.com/KimMachineGun/automemlimit
const (
	cgroupV2CPU    = "/sys/fs/cgroup/cpu.max"
	cgroupV1CPUQuo = "/sys/fs/cgroup/cpu/cpu.cfs_quota_us"
	cgroupV1CPUPed = "/sys/fs/cgroup/cpu/cpu.cfs_period_us"

	cgroupV2Memory = "/sys/fs/cgroup/memory.max"
	cgroupV1Memory = "/sys/fs/cgroup/memory/memory.limit_in_bytes"
)

// The share of the memory of the container that the runtime of Go may use.
//
// The limit of the memory of the container is the memory of the whole process,
// and the heap of Go is the largest part of it but not the whole of it: the
// runtime, the stacks of the goroutines and the memory that the system calls of
// the machine hold are outside of the heap. The nine tenths leave the instance a
// tenth of the memory of the container to be a process in, which is the share
// that the package that the plan names leaves it
// (../docs/plan/04-architecture-hardening.md, stage A6, `automemlimit`).
const memoryLimitShare = 0.9

// SetContainerLimits makes the runtime of Go aware of the limits of the container
// that holds the instance.
//
// The plan asks for `automaxprocs` and `automemlimit`
// (../docs/plan/04-architecture-hardening.md, stage A6), and the repository holds
// nine direct dependencies and keeps it that way, so the two effects are written
// here: the number of the processors of the runtime is lowered to the CPU that
// the container may use, and the limit of the memory of the runtime is set to the
// share of the memory that the container may use.
//
// Nothing of it is done when the machine holds no cgroup, which is the machine
// that runs the instance without a container: the runtime of Go reads the
// machine itself then, and a process that lowered its own number of processors on
// a machine of its own would be a process that does half of the work that the
// machine pays for.
//
// The answer tells what was done, so that the start up of the instance may say it
// in one line of its log, and so that an operator reads the limits that the
// instance took rather than the limits that they hoped it took.
//
// Source: github.com/uber-go/automaxprocs, github.com/KimMachineGun/automemlimit
func SetContainerLimits() (Report, error) {
	cpu, err := setMaxProcs()
	if err != nil {
		return Report{}, err
	}

	memory, err := setMemoryLimit()
	if err != nil {
		return Report{}, err
	}

	return Report{Procs: cpu.procs, ProcsFrom: cpu.from, Memory: memory.limit, MemoryFrom: memory.from}, nil
}

// Report tells what the limits of the container were read as.
//
// The fields are the ones that the start up of the instance logs, and a field is
// zero when the limit of it was not read: the number of the processors is zero
// when the cgroup holds none, and the limit of the memory is zero when the cgroup
// holds none.
type Report struct {
	// Procs is the number of the processors of the runtime after the call, and
	// it is the number of the processors of the machine.
	Procs int

	// ProcsFrom is the file of the cgroup that the number of the processors
	// came from, and it is empty when the machine holds no cgroup.
	ProcsFrom string

	// Memory is the limit of the memory of the runtime in bytes, and it is
	// zero when the runtime holds no limit of its own.
	Memory int64

	// MemoryFrom is the file of the cgroup that the limit of the memory came
	// from, and it is empty when the machine holds no cgroup.
	MemoryFrom string
}

// maxProcs is the answer of the reader of the CPU of the container.
type maxProcs struct {
	// procs is the number of the processors that the runtime holds after the
	// call.
	procs int

	// from is the file that the number came from, or the empty string.
	from string
}

// setMaxProcs lowers the number of the processors of the runtime to the CPU that
// the container may use.
//
// The number is lowered and never raised: the CPU of the cgroup is a bound rather
// than a grant, and a machine that runs the instance without a container of its
// own holds no cgroup at all. A cgroup that names a share of the CPU rather than a
// number of the cores - which is what a quota that the period divides is - is read
// as the number that the share reaches, rounded up, so that a container of half a
// core runs the runtime on one processor rather than on none.
//
// Source: github.com/uber-go/automaxprocs
func setMaxProcs() (maxProcs, error) {
	limit, from := readCPUQuota()
	if limit <= 0 {
		return maxProcs{procs: runtime.GOMAXPROCS(0)}, nil
	}

	current := runtime.GOMAXPROCS(0)
	if limit >= current {
		// The runtime of Go already runs on at most the CPU that the
		// container may use, which is the case of a machine of its own and
		// the case of a container that was given every core.
		return maxProcs{procs: current, from: from}, nil
	}

	return maxProcs{procs: runtime.GOMAXPROCS(limit), from: from}, nil
}

// readCPUQuota answers with the number of the processors of the cgroup of the
// machine, and with the file that the number came from.
//
// It answers with zero when the machine holds no cgroup, when the cgroup names no
// limit, and when the limit is not a number that the instance may read.
//
// The second version of the cgroup holds the limit of the CPU in one file, as the
// quota and the period in one line, and it names the absence of a limit with the
// word `max`. The first version holds the two numbers in two files, and it names
// the absence of a limit with -1 in the quota.
//
// Source: github.com/uber-go/automaxprocs, internal/cgroups of the standard
// library of Go
func readCPUQuota() (int, string) {
	if quota, period, ok := readCPUMax(); ok {
		return cores(quota, period), cgroupV2CPU
	}

	quota, ok := readNumber(cgroupV1CPUQuo)
	if !ok || quota <= 0 {
		return 0, ""
	}
	period, ok := readNumber(cgroupV1CPUPed)
	if !ok || period <= 0 {
		return 0, ""
	}

	return cores(quota, period), cgroupV1CPUQuo
}

// readCPUMax reads the file of the second version of the cgroup.
//
// The line is the quota and the period, separated by a space, and the quota is
// the word `max` when the container is limited by nothing.
func readCPUMax() (quota int64, period int64, ok bool) {
	raw, err := os.ReadFile(cgroupV2CPU)
	if err != nil {
		return 0, 0, false
	}

	fields := strings.Fields(string(raw))
	if len(fields) != 2 {
		return 0, 0, false
	}

	quota, err = strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		// The word `max` is the whole of the absence of a limit, and it does
		// not parse as a number. Every other word is a file that this
		// reader does not know, and it is read as the absence of a limit as
		// well, because a limit that is misread is a runtime that is slowed
		// for no reason.
		return 0, 0, false
	}

	period, err = strconv.ParseInt(fields[1], 10, 64)
	if err != nil || period <= 0 {
		return 0, 0, false
	}

	return quota, period, true
}

// cores answers with the number of the processors that the quota of the CPU
// reaches.
//
// The answer is rounded up and it is at least one, because a container that is
// given a part of a core still runs: a runtime of zero processors is a runtime
// that does nothing, and the scheduler of Go runs a goroutine on the processor of
// the machine anyway.
func cores(quota, period int64) int {
	if quota <= 0 || period <= 0 {
		return 0
	}

	n := int((quota + period - 1) / period)
	if n < 1 {
		return 1
	}
	return n
}

// memLimit is the answer of the reader of the memory of the container.
type memLimit struct {
	// limit is the limit of the memory of the runtime in bytes, and it is
	// zero when the runtime holds no limit of its own.
	limit int64

	// from is the file that the limit came from, or the empty string.
	from string
}

// setMemoryLimit sets the limit of the memory of the runtime to the share of the
// memory that the container may use.
//
// The limit is set and never raised: the memory of the cgroup is a bound, and the
// runtime of Go holds no limit of its own until one is set. A cgroup that names no
// limit leaves the runtime without one.
//
// Source: github.com/KimMachineGun/automemlimit
func setMemoryLimit() (memLimit, error) {
	limit, from := readMemoryLimit()
	if limit <= 0 {
		return memLimit{}, nil
	}

	share := int64(float64(limit) * memoryLimitShare)
	debug.SetMemoryLimit(share)

	return memLimit{limit: share, from: from}, nil
}

// readMemoryLimit answers with the memory that the cgroup of the machine allows,
// and with the file that the answer came from.
//
// It answers with zero when the machine holds no cgroup, and when the cgroup names
// no limit: the second version of the cgroup names the absence of a limit with the
// word `max`, and the first version names it with a number that is larger than any
// machine, which is the number that this reader refuses.
//
// Source: github.com/KimMachineGun/automemlimit
func readMemoryLimit() (int64, string) {
	limit, ok := readNumber(cgroupV2Memory)
	if ok {
		return limit, cgroupV2Memory
	}

	limit, ok = readNumber(cgroupV1Memory)
	if !ok {
		return 0, ""
	}

	// The first version of the cgroup names the absence of a limit with a
	// number that is the whole of the address space, which is not a limit that
	// the memory of the runtime may be set to: the runtime of Go holds no limit
	// of its own, and a limit that large is a limit that no machine reaches.
	if limit >= memoryOfEveryAddressSpace {
		return 0, ""
	}

	return limit, cgroupV1Memory
}

// memoryOfEveryAddressSpace is the smallest of the numbers that the first version
// of the cgroup uses for the absence of a limit of the memory.
//
// It is the number of the bytes of 2^63 written as the largest number the signed
// integer of 64 bits holds, because the file of the memory of a cgroup that names
// no limit holds the number of the bytes of the whole address space, and that
// number is one above the largest signed number: the reader parses the file as a
// signed number and refuses everything that is not one, so the file of a cgroup
// that names no limit is refused by the parse rather than by this bound. The
// bound stays here for the runtime of a kernel that writes the number as the
// largest signed number instead.
const memoryOfEveryAddressSpace = int64(^uint64(0) >> 1)

// readNumber reads the file of a cgroup that holds one number.
//
// It answers with the number and with whether the file held a number at all. A
// file that is not there, which is the case of every machine that runs no
// container, and a file whose content is not a number, are the same answer: the
// limits of the container are not there to be read.
func readNumber(path string) (int64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}

	n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, false
	}

	return n, true
}
