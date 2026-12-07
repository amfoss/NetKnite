package tracker

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const PriorityCgroupProcs = "/sys/fs/cgroup/priority_group/cgroup.procs"

// GetPriorityPIDs reads all PIDs currently inside NetKnite's priority_group cgroup.
func GetPriorityPIDs() ([]int, error) {
	file, err := os.Open(PriorityCgroupProcs)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var pids []int
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		pid, err := strconv.Atoi(line)
		if err != nil {
			continue
		}
		pids = append(pids, pid)
	}
	return pids, scanner.Err()
}

// GetPIDsByName scans /proc and returns all PIDs whose /proc/<pid>/comm matches processName.
func GetPIDsByName(processName string) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}

	var matchedPIDs []int
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// Only look at numeric folders (actual PIDs)
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		commBytes, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "comm"))
		if err != nil {
			// Process may have exited between ReadDir and ReadFile
			continue
		}

		if strings.TrimSpace(string(commBytes)) == processName {
			matchedPIDs = append(matchedPIDs, pid)
		}
	}
	return matchedPIDs, nil
}

// GetSocketInodes walks /proc/<pid>/fd for each PID and returns a map of socketInode -> pid.
func GetSocketInodes(pids []int) map[string]int {
	socketInodes := make(map[string]int)

	for _, pid := range pids {
		fdDir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
		fdEntries, err := os.ReadDir(fdDir)
		if err != nil {
			// Process exited or we lack permission to inspect it
			continue
		}

		for _, fdEntry := range fdEntries {
			linkPath := filepath.Join(fdDir, fdEntry.Name())
			target, err := os.Readlink(linkPath)
			if err != nil {
				// Socket closed mid-scan
				continue
			}

			// Look for symlinks formatted as: socket:[123456]
			if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
				inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
				socketInodes[inode] = pid
			}
		}
	}
	return socketInodes
}
