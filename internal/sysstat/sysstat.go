// Package sysstat samples the process tree under each pane, which tells the
// poller whether an agent still runs there and which CLI it is.
package sysstat

type ProcStat struct {
	Procs int
	OK    bool
	// Children names what the root pid runs directly, one entry per child
	// process, as the program was invoked. A tmux pane's root is its shell,
	// so this is the agent that shell is running right now.
	Children []string
}
