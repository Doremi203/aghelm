//go:build windows

package sysstat

import (
	"github.com/Doremi203/aghelm/internal/proctree"
	"github.com/shirou/gopsutil/v4/process"
)

// Trees reports how many processes run under each requested root and what
// the root runs directly. The tree comes from one Toolhelp snapshot of the
// machine; each visited process is opened for its creation time, which
// tells a live child from an orphan of an earlier holder of the pid.
func Trees(rootPIDs []int) map[int]ProcStat {
	stats := make(map[int]ProcStat, len(rootPIDs))
	if len(rootPIDs) == 0 {
		return stats
	}
	entries, err := proctree.Snapshot()
	if err != nil {
		return stats
	}
	alive := make(map[int]bool, len(entries))
	children := map[int][]proctree.Entry{}
	for _, entry := range entries {
		alive[entry.PID] = true
		// The idle process names itself as its own parent.
		if entry.PID != entry.PPID {
			children[entry.PPID] = append(children[entry.PPID], entry)
		}
	}

	for _, root := range rootPIDs {
		if !alive[root] {
			continue
		}
		stat := ProcStat{OK: true}
		seen := map[int]bool{}
		var walk func(pid int, created int64)
		walk = func(pid int, created int64) {
			seen[pid] = true
			stat.Procs++
			for _, child := range children[pid] {
				if seen[child.PID] {
					continue
				}
				childCreated, ok := createdAfter(child.PID, created)
				if !ok {
					continue
				}
				if pid == root {
					stat.Children = append(stat.Children, child.Name)
				}
				walk(child.PID, childCreated)
			}
		}
		// An unreadable root gets no entry, as on Unix, not a partial one.
		created, ok := createdAfter(root, 0)
		if !ok {
			continue
		}
		walk(root, created)
		stats[root] = stat
	}
	return stats
}

// createdAfter returns a process's creation time in milliseconds. Windows
// never reparents: a process whose parent exited keeps naming that pid, so
// a child created before parentCreated is an orphan of an earlier holder of
// the pid and answers false, as does a process that cannot be opened.
func createdAfter(pid int, parentCreated int64) (int64, bool) {
	proc, err := process.NewProcess(int32(pid))
	if err != nil {
		return 0, false
	}
	created, err := proc.CreateTime()
	if err != nil || created < parentCreated {
		return 0, false
	}
	return created, true
}
