//go:build !windows

package sysstat

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

func nextField(line string) (string, string) {
	line = strings.TrimLeft(line, " ")
	if i := strings.IndexByte(line, ' '); i >= 0 {
		return line[:i], line[i+1:]
	}
	return line, ""
}

// Trees reports how many processes run under each requested root and what
// the root runs directly, from one ps pass over the machine and a second
// limited to the roots' own children. tmux pane pids are shells whose real
// work happens in child processes. A zombie, a child that exited and was
// never reaped, runs nothing and is left out.
func Trees(rootPIDs []int) map[int]ProcStat {
	stats := make(map[int]ProcStat, len(rootPIDs))
	if len(rootPIDs) == 0 {
		return stats
	}
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,stat=").Output()
	if err != nil {
		return stats
	}

	procs := map[int]bool{}
	children := map[int][]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || strings.HasPrefix(fields[2], "Z") {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		procs[pid] = true
		children[ppid] = append(children[ppid], pid)
	}

	for _, root := range rootPIDs {
		if !procs[root] {
			continue
		}
		stat := ProcStat{OK: true}
		seen := map[int]bool{}
		var walk func(pid int)
		walk = func(pid int) {
			if seen[pid] {
				return
			}
			seen[pid] = true
			stat.Procs++
			for _, child := range children[pid] {
				walk(child)
			}
		}
		walk(root)
		stats[root] = stat
	}
	nameChildren(stats, children)
	return stats
}

// nameChildren fills in what each root runs directly. The programs come
// from a second ps limited to those pids: arguments cost the kernel a
// lookup per process, which is worth paying for a pane's own children and
// not for every process on the machine.
func nameChildren(stats map[int]ProcStat, children map[int][]int) {
	var wanted []string
	for root := range stats {
		for _, child := range children[root] {
			wanted = append(wanted, strconv.Itoa(child))
		}
	}
	if len(wanted) == 0 {
		return
	}
	// ps exits non-zero when every pid it was given has gone, which is a
	// child that ended between the two calls rather than a failure: there is
	// nothing left to name and the next sample sees whatever replaced it.
	out, err := psForPIDs(wanted).Output()
	if err != nil {
		return
	}
	applyChildNames(stats, children, string(out))
}

func psForPIDs(pids []string) *exec.Cmd {
	// Several -p pids make macOS ps look up the terminal of every process on
	// the machine unless -x waives its terminal filter. Linux reads -x as
	// every process.
	flags := "-o"
	if runtime.GOOS == "darwin" {
		flags = "-xo"
	}
	return exec.Command("ps", flags, "pid=,ppid=,args=", "-p", strings.Join(pids, ","))
}

// applyChildNames matches the second ps pass back to the tree the first one
// built. The parent has to still be the root it was sampled under: a child
// that exited between the two calls leaves its pid free for a process that
// is nothing to do with this pane.
func applyChildNames(stats map[int]ProcStat, children map[int][]int, psOutput string) {
	type child struct {
		ppid    int
		command string
	}
	named := map[int]child{}
	for _, line := range strings.Split(strings.TrimSpace(psOutput), "\n") {
		pidText, rest := nextField(line)
		ppidText, rest := nextField(rest)
		command, _ := nextField(rest)
		pid, err1 := strconv.Atoi(pidText)
		ppid, err2 := strconv.Atoi(ppidText)
		if err1 != nil || err2 != nil || command == "" {
			continue
		}
		named[pid] = child{ppid: ppid, command: command}
	}
	for root, stat := range stats {
		for _, pid := range children[root] {
			if named[pid].ppid == root {
				stat.Children = append(stat.Children, named[pid].command)
			}
		}
		stats[root] = stat
	}
}
