package main

import (
	"fmt"
	"os"

	"github.com/varunlokare/NetKnite/internal/tracker"
)

func main() {
	targetApp := "brave"
	if len(os.Args) > 1 {
		targetApp = os.Args[1]
	}

	pids, err := tracker.GetPIDsByName(targetApp)
	if err != nil {
		fmt.Printf("Error scanning /proc: %v\n", err)
		os.Exit(1)
	}

	inodes := tracker.GetSocketInodes(pids)

	fmt.Printf("Target app: %s\n", targetApp)
	fmt.Printf("Found %d PID(s): %v\n", len(pids), pids)
	fmt.Printf("Found %d open socket inode(s)\n", len(inodes))

	// Print up to 5 sample inodes
	shown := 0
	for inode, pid := range inodes {
		fmt.Printf("  PID %d -> socket:[%s]\n", pid, inode)
		shown++
		if shown >= 5 {
			break
		}
	}
}
