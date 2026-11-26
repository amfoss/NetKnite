#!/bin/bash 
set -e

sudo mkdir -p /sys/fs/cgroup/throttle_group

echo $PPID | sudo tee /sys/fs/cgroup/throttle_group/cgroup.procs > /dev/null

echo "A Cgroup is created and PID ($PPID) is trapped "
