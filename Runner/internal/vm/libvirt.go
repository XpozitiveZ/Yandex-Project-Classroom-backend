package vm

import (
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

type commandFunc func(context.Context, io.Reader, string, ...string) (string, error)

func runCommand(ctx context.Context, input io.Reader, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = input
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return string(out), ctx.Err()
	}
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

type libvirt struct{ command commandFunc }

func (v libvirt) run(ctx context.Context, args ...string) (string, error) {
	return v.command(ctx, nil, "virsh", append([]string{"--connect", "qemu:///system"}, args...)...)
}

type Machine struct {
	name, id, ip, mac string
	bootstrapMAC      string
	cpus, memoryMiB   int
}

const (
	pairNetwork      = "classroom-runner-smoke"
	bootstrapNetwork = "classroom-runner-bootstrap"
	workerIP         = "192.168.243.2"
	checkerIP        = "192.168.243.3"
	workerMAC        = "52:54:00:f3:01:02"
	checkerMAC       = "52:54:00:f3:01:03"
	workerBootMAC    = "52:54:00:f3:01:04"
	checkerBootMAC   = "52:54:00:f3:01:05"
)

func newUUID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = (id[6] & 15) | 64
	id[8] = (id[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}

func domainXML(machine Machine, disk, seed string) string {
	cpu := ""
	bootstrap := ""
	if machine.name == "worker" {
		cpu = `<cpu mode="host-passthrough"/>`
	}
	if machine.bootstrapMAC != "" {
		bootstrap = interfaceXML(bootstrapNetwork, machine.bootstrapMAC)
	}
	return fmt.Sprintf(`<domain type="kvm">
  <name>%s</name><uuid>%s</uuid>
  <memory unit="MiB">%d</memory><vcpu>%d</vcpu>
  <os><type arch="x86_64" machine="q35">hvm</type><boot dev="hd"/></os>
  <features><acpi/><apic/></features>%s
  <devices>
    <disk type="file" device="disk">
      <driver name="qemu" type="qcow2" discard="unmap"/><source file="%s"/><target dev="vda" bus="virtio"/>
    </disk>
    <disk type="file" device="cdrom">
      <driver name="qemu" type="raw"/><source file="%s"/><target dev="sda" bus="sata"/><readonly/>
    </disk>
    %s%s
    <serial type="pty"><target port="0"/></serial>
  </devices>
</domain>`, machine.name, machine.id, machine.memoryMiB, machine.cpus, cpu,
		xmlAttribute(disk), xmlAttribute(seed), interfaceXML(pairNetwork, machine.mac), bootstrap)
}

func interfaceXML(network, mac string) string {
	return fmt.Sprintf(`<interface type="network"><mac address="%s"/><source network="%s"/><model type="virtio"/></interface>`, mac, network)
}

func xmlAttribute(value string) string {
	var escaped strings.Builder
	_ = xml.EscapeText(&escaped, []byte(value))
	return escaped.String()
}

func networkXML(id string, bootstrap bool, bridge string) string {
	bridgeElement := ""
	if bridge != "" {
		bridgeElement = fmt.Sprintf(`<bridge name="%s"/>`, xmlAttribute(bridge))
	}
	if bootstrap {
		return fmt.Sprintf(`<network><name>%s</name><uuid>%s</uuid><forward mode="nat"/>%s
  <ip address="192.168.244.1" prefix="24">
    <dhcp>
      <host mac="%s" name="worker" ip="192.168.244.2"/>
      <host mac="%s" name="checker" ip="192.168.244.3"/>
    </dhcp>
  </ip>
</network>`, bootstrapNetwork, id, bridgeElement, workerBootMAC, checkerBootMAC)
	}
	return fmt.Sprintf(`<network><name>%s</name><uuid>%s</uuid><dns enable="no"/>%s
  <ip address="192.168.243.1" prefix="24">
    <dhcp>
      <host mac="%s" name="worker" ip="%s"/>
      <host mac="%s" name="checker" ip="%s"/>
    </dhcp>
  </ip>
</network>`, pairNetwork, id, bridgeElement, workerMAC, workerIP, checkerMAC, checkerIP)
}

func (v libvirt) remove(ctx context.Context, kind, id string) error {
	if id == "" {
		return nil
	}
	list, destroy := "list", "destroy"
	if kind == "network" {
		list, destroy = "net-list", "net-destroy"
	}
	active, err := v.run(ctx, list, "--uuid")
	if err != nil || !containsLine(active, id) {
		return err
	}
	if _, err := v.run(ctx, destroy, id); err != nil {
		// A transient object can disappear between the list and destroy calls.
		active, listErr := v.run(ctx, list, "--uuid")
		if listErr != nil || containsLine(active, id) {
			return errors.Join(err, listErr)
		}
	}
	return nil
}

func (v libvirt) shutdown(ctx context.Context, id string) error {
	if _, err := v.run(ctx, "shutdown", id); err != nil {
		return err
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		active, err := v.run(ctx, "list", "--uuid")
		if err != nil || !containsLine(active, id) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func containsLine(output, target string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == target {
			return true
		}
	}
	return false
}
