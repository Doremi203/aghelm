package sysstat

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Doremi203/aghelm/internal/testenv"
)

func TestTreesSelf(t *testing.T) {
	pid := os.Getpid()
	stat := Trees([]int{pid})[pid]
	if !stat.OK {
		t.Fatal("expected OK stat for current process")
	}
	if stat.Procs < 1 {
		t.Fatalf("own tree counts %d processes", stat.Procs)
	}
}

func TestTreesInvalid(t *testing.T) {
	if Trees([]int{-1})[-1].OK {
		t.Fatal("negative pid should not be OK")
	}
	if len(Trees(nil)) != 0 {
		t.Fatal("no pids should yield no stats")
	}
}

// The poller identifies the CLI a pane is running from the pane shell's own
// children, so a tree sample has to name them.
func TestTreesNamesDirectChildren(t *testing.T) {
	testenv.SkipPOSIXShell(t)
	// sh forks for a two-command script rather than exec'ing over itself,
	// so sleep lands a level below and proves only children are reported.
	child := exec.Command("sh", "-c", "sleep 5; true")
	if err := child.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	t.Cleanup(func() {
		child.Process.Kill()
		child.Wait()
	})

	var children []string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stat, sampled := Trees([]int{os.Getpid()})[os.Getpid()]
		if !sampled || !stat.OK {
			t.Fatal("no tree sample for the test process")
		}
		children = stat.Children
		if slices.ContainsFunc(children, func(c string) bool { return filepath.Base(c) == "sh" }) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !slices.ContainsFunc(children, func(c string) bool { return filepath.Base(c) == "sh" }) {
		t.Fatalf("children = %v, want one named sh", children)
	}
	if slices.ContainsFunc(children, func(c string) bool { return filepath.Base(c) == "sleep" }) {
		t.Fatalf("children = %v, want no grandchild in it", children)
	}
}

// One ps call names the children of every pane at once, so each name has to
// land on the root that started it.
func TestTreesNamesTheChildrenOfEachRoot(t *testing.T) {
	testenv.SkipPOSIXShell(t)
	start := func(name string, args ...string) int {
		cmd := exec.Command(name, args...)
		if err := cmd.Start(); err != nil {
			t.Fatalf("start %s: %v", name, err)
		}
		t.Cleanup(func() {
			cmd.Process.Kill()
			cmd.Wait()
		})
		return cmd.Process.Pid
	}
	start("sleep", "5")
	shell := start("sh", "-c", "sleep 5; true")
	self := os.Getpid()

	wantSelf, wantShell := []string{"sh", "sleep"}, []string{"sleep"}
	var gotSelf, gotShell []string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stats := Trees([]int{self, shell})
		gotSelf, gotShell = childNames(stats[self]), childNames(stats[shell])
		if slices.Equal(gotSelf, wantSelf) && slices.Equal(gotShell, wantShell) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("children of the test process = %v, want %v; of its shell = %v, want %v", gotSelf, wantSelf, gotShell, wantShell)
}

func childNames(stat ProcStat) []string {
	var names []string
	for _, command := range stat.Children {
		names = append(names, filepath.Base(command))
	}
	slices.Sort(names)
	return names
}
