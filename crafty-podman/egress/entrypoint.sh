#!/bin/sh
set -eu

# Everything this namespace sends to port 443 goes to the relay, and every DNS
# query goes to the stub. The shared namespace is crafty's too.
iptables -t nat -A OUTPUT -p tcp --dport 443 -j REDIRECT --to-ports 15001
iptables -t nat -A OUTPUT -p udp --dport 53 -j REDIRECT --to-ports 5353

exec /usr/local/bin/egress
