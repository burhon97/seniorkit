//go:build unix

package host

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// processTable lists every process with its parent and command line.
func processTable() map[int]proc {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=,args=").Output()
	if err != nil {
		return nil
	}
	t := map[int]proc{}
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		t[pid] = proc{ppid: ppid, args: strings.Join(f[2:], " ")}
	}
	return t
}
