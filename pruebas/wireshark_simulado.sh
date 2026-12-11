#!/bin/bash
# Wireshark simulado: guarda los argumentos y lo que recibe por la entrada estándar
echo "$@" >> /tmp/ws/args
if [ "$3" = "-" ]; then cat > /tmp/ws/stdin.pcap; fi
