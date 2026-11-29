#!/bin/bash
set -e

sudo nft add table inet traffic_shaper
sudo nft flush table inet traffic_shaper
sudo nft add chain inet traffic_shaper traffic_output { type filter hook output priority 0 \; }
sudo nft add rule inet traffic_shaper traffic_output socket cgroupv2 level 1 "priority_group" counter meta mark set 100

echo "Priority tag applied: priority_group traffic marked with fwmark 100."
