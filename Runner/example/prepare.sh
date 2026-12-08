#!/usr/bin/env bash
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive
image_name=resolute-server-cloudimg-amd64.img
image_dir=/var/lib/libvirt/images/clouds/images
apt_options=(-o Acquire::Retries=3)

case "${1:-}" in
    "")
        # Runner исполняет setup-скрипт внутри checker.
        apt-get "${apt_options[@]}" install -y --no-install-recommends python3 openssh-client
        ;;
    --worker)
        # Подготовка отдельной Ubuntu ВМ для локальной проверки учителем.
        test -c /dev/kvm || { echo "Включите nested KVM для этой ВМ" >&2; exit 1; }
        apt-get "${apt_options[@]}" update
        worker_packages=(
            python3 openssh-client make git curl jq wget docker.io docker-compose-v2
            libvirt-daemon-system libvirt-clients qemu-system-x86 qemu-utils
            virtinst cloud-image-utils
        )
        apt-get "${apt_options[@]}" install -y --no-install-recommends "${worker_packages[@]}"
        systemctl enable --now docker libvirtd
        virsh -c qemu:///system net-autostart default
        if ! virsh -c qemu:///system net-list --name | grep -Fxq default; then
            virsh -c qemu:///system net-start default
        fi

        install -d -m 0755 "$image_dir"
        if [[ ! -s "$image_dir/$image_name" ]]; then
            tmp=$(mktemp "$image_dir/.cloud-maker.XXXXXX")
            trap 'rm -f -- "$tmp"' EXIT
            wget -q -O "$tmp" "https://cloud-images.ubuntu.com/resolute/current/$image_name"
            qemu-img info "$tmp" >/dev/null
            chmod 0644 "$tmp"
            mv -fT -- "$tmp" "$image_dir/$image_name"
        fi
        ;;
    *)
        echo "Использование: bash prepare.sh [--worker]" >&2
        exit 2
        ;;
esac

apt-get clean
