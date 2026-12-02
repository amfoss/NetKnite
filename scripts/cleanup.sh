#!/bin/bash 

set -e

sudo tc qdisc del dev wlo1 root 2>/dev/null || true

sudo nft delete table inet traffic_shaper 2>/dev/null || true 

echo "NetKnite rules cleared: wlo1 restored to default full-speed networking."

