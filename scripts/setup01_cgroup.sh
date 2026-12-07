#!/bin/bash

set -e

sudo mkdir -p /sys/fs/cgroup/priority_group

echo $PPID | sudo tee /sys/fs/cgroup/priority_group/cgroup.procs > /dev/null

echo "Priority cgroup created successfully!"

echo "Parent process $PPID added to priority_group."
