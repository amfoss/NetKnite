#!/bin/bash 

set -e

NETWORK="wlo1"

sudo tc qdisc del dev $NETWORK root 2>/dev/null || true 

sudo tc qdisc add dev $NETWORK root handle 1: htb default 20

sudo tc class add dev $NETWORK parent 1: classid 1:1 htb rate 100mbit ceil 100mbit

sudo tc class add dev $NETWORK parent 1:1 classid 1:10 htb rate 90mbit ceil 100mbit prio 1 

sudo tc class add dev $NETWORK parent 1:1 classid 1:20 htb rate 1mbit ceil 1mbit prio 2

sudo tc filter add dev $NETWORK protocol ip parent 1:0 prio 1 handle 100 fw flowid 1:10

sudo tc filter add dev $NETWORK protocol ipv6 parent 1:0 prio 2 handle 100 fw flowid 1:10

echo "HTB applied on $NETWORK: priority_group (fwmark 100) -> 1:10; default background -> 1:20 (1mbit)."
