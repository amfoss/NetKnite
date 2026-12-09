package main

import (
	"fmt"
	"os"

	"github.com/varunlokare/NetKnite/internal/tracker"
)

func main() {
	var pids []int
	var err error
	source := "priority_group cgroup"

	if len(os.Args) > 1 {
		targetApp := os.Args[1]
		source = "process name: " + targetApp
		pids, err = tracker.GetPIDsByName(targetApp)
	} else {
		pids, err = tracker.GetPriorityPIDs()
	}

	if err != nil {
		fmt.Printf("Error reading PIDs (%s): %v\n", source, err)
		os.Exit(1)
	}

	inodes := tracker.GetSocketInodes(pids)
	sockets := tracker.GetActiveSockets(inodes)

	fmt.Printf("Tracking (%s) -> %d PID(s), %d socket inode(s), %d active remote connection(s)\n\n",
		source, len(pids), len(inodes), len(sockets))

	for _, s := range sockets {
		fmt.Printf("  [%-4s] PID %-6d | inode %-8s -> %s:%d\n",
			s.Protocol, s.PID, s.Inode, s.RemoteIP, s.Port)
	}

	if primary, ok := tracker.PickPrimaryTarget(sockets); ok {

		fmt.Printf("\nPrimary ping target: %s (via %s, port %d)\n",
			primary.RemoteIP, primary.Protocol, primary.Port)
	} else {
		fmt.Println("\nNo active remote connections found.")

	}
}
