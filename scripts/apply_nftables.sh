#!/bin/bash
set -e

sudo nft add table inet traffic_shaper
sudo nft flush table inet traffic_shaper

sudo nft add chain inet traffic_shaper traffic_output { type filter hook output priority 0 \; }

sudo nft add rule inet traffic_shaper traffic_output socket cgroupv2 level 1 "throttle_group" counter meta mark set 200

echo "Firewall wristband applied: throttle_group traffic marked with fwmark 200."
