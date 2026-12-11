#!/bin/sh
set -eu

test -c /dev/kvm || { echo 'Nested KVM is unavailable in worker' >&2; exit 1; }
upgrade=false
if [ "${1:-}" = --upgrade ]; then
    upgrade=true
    shift
fi
export DEBIAN_FRONTEND=noninteractive
for source in /etc/apt/sources.list /etc/apt/sources.list.d/ubuntu.*; do
    if [ -f "$source" ]; then
        sed -i 's|http://|https://|g' "$source"
    fi
done
apt-get -o Acquire::Retries=3 update
if "$upgrade"; then
    apt-get -o Acquire::Retries=3 upgrade -y
    set -- docker-compose-v2 "$@"
fi
apt-get -o Acquire::Retries=3 install -y --no-install-recommends \
    docker.io libvirt-daemon-system libvirt-clients qemu-system-x86 "$@"
apt-get clean
systemctl start docker
virsh --connect qemu:///system list --all
