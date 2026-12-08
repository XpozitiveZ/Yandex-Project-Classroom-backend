#!/bin/sh
set -eu

fixture=/var/lib/libvirt/images/runner-smoke
systemctl start docker
truncate -s 1M "$fixture/boot.img"
docker build --tag classroom-runner-smoke "$fixture"
