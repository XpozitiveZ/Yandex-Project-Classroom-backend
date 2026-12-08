#!/bin/sh
set -eu

fixture=/var/lib/libvirt/images/runner-smoke

container_virsh() {
    docker run --rm --network none \
        --mount type=bind,source=/run/libvirt,target=/run/libvirt,readonly \
        --mount "type=bind,source=$fixture,target=/fixture,readonly" \
        classroom-runner-smoke "$@"
}

test "$(hostname)" = worker
test -z "$(ip -4 route show default)"

container_virsh create /fixture/nested.xml
test "$(container_virsh list --all --name | sed '/^$/d')" = nested-smoke
test "$(container_virsh domstate nested-smoke)" = running
virsh --connect qemu:///system qemu-monitor-command nested-smoke '{"execute":"query-kvm"}' \
    | python3 -c 'import json, sys; assert json.load(sys.stdin)["return"]["enabled"]'

for _ in $(seq 1 30); do
    if grep -Fq CLASSROOM_NESTED_OK "$fixture/serial.log"; then
        break
    fi
    sleep 1
done
grep -Fq CLASSROOM_NESTED_OK "$fixture/serial.log"
container_virsh destroy nested-smoke
domains=$(virsh --connect qemu:///system list --all --name)
if echo "$domains" | grep -Fxq nested-smoke; then
    echo 'Nested domain survived destroy' >&2
    exit 1
fi

mkdir -p /run/runner-smoke
printf '%s\n' classroom-runner-smoke >/run/runner-smoke/probe
systemd-run --quiet --unit=classroom-runner-probe \
    /usr/bin/python3 -m http.server 8080 --bind 0.0.0.0 --directory /run/runner-smoke
for _ in $(seq 1 10); do
    if python3 -c 'from urllib.request import urlopen; urlopen("http://127.0.0.1:8080/probe", timeout=1)' 2>/dev/null; then
        echo 'Nested guest booted with KVM and was removed from worker'
        exit 0
    fi
    sleep 1
done
exit 1
