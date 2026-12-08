package vm

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed smoke/Dockerfile smoke/prepare.sh smoke/fixture.sh smoke/check.sh smoke/nested.xml
var guestFiles embed.FS

type guestAccess struct {
	command              commandFunc
	dir, key, knownHosts string
	publicKey            string
}

func newGuestAccess(ctx context.Context, command commandFunc, parent string) (*guestAccess, error) {
	dir, err := os.MkdirTemp(parent, "ssh-")
	if err != nil {
		return nil, err
	}
	g := &guestAccess{command: command, dir: dir, key: filepath.Join(dir, "runner"), knownHosts: filepath.Join(dir, "known_hosts")}
	if _, err := command(ctx, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", g.key); err != nil {
		return nil, err
	}
	publicKey, err := os.ReadFile(g.key + ".pub")
	if err != nil {
		return nil, err
	}
	g.publicKey = strings.TrimSpace(string(publicKey))
	return g, nil
}

func (g *guestAccess) close() {
	// This directory holds only the temporary credentials for this run.
	_ = os.RemoveAll(g.dir)
}

func (g *guestAccess) makeSeed(ctx context.Context, machine Machine, dir string, boot []byte) (string, error) {
	hostKey := filepath.Join(g.dir, machine.name+"-host")
	if _, err := g.command(ctx, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", hostKey); err != nil {
		return "", err
	}
	private, err := os.ReadFile(hostKey)
	if err != nil {
		return "", err
	}
	public, err := os.ReadFile(hostKey + ".pub")
	if err != nil {
		return "", err
	}
	publicKey := strings.TrimSpace(string(public))
	if err := appendKnownHost(g.knownHosts, machine.ip+" "+publicKey+"\n"); err != nil {
		return "", err
	}
	userData := fmt.Sprintf(`#cloud-config
hostname: %s
manage_etc_hosts: false
ssh_pwauth: false
ssh_keys:
  ed25519_private: %q
  ed25519_public: %q
users:
  - name: runner
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
    lock_passwd: true
    ssh_authorized_keys:
      - %q
bootcmd:
  - [sh, -c, "grep -Fxq '%s worker' /etc/hosts || echo '%s worker' >> /etc/hosts"]
  - [sh, -c, "grep -Fxq '%s checker' /etc/hosts || echo '%s checker' >> /etc/hosts"]
`, machine.name, string(private), publicKey, g.publicKey, workerIP, workerIP, checkerIP, checkerIP)
	if len(boot) != 0 {
		files, err := workerCloudConfig(boot)
		if err != nil {
			return "", err
		}
		userData += files
	}
	userPath := filepath.Join(g.dir, machine.name+"-user")
	metaPath := filepath.Join(g.dir, machine.name+"-meta")
	netPath := filepath.Join(g.dir, machine.name+"-network")
	metadata := fmt.Sprintf("instance-id: %s\nlocal-hostname: %s\n", machine.id, machine.name)
	for path, content := range map[string]string{userPath: userData, metaPath: metadata, netPath: guestNetwork(machine)} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			return "", err
		}
	}
	seed := filepath.Join(dir, machine.name+"-seed.iso")
	if _, err := g.command(ctx, nil, "cloud-localds", "--network-config="+netPath, seed, userPath, metaPath); err != nil {
		return "", err
	}
	return seed, os.Chmod(seed, 0644)
}

func guestNetwork(machine Machine) string {
	network := fmt.Sprintf(`version: 2
ethernets:
  smoke:
    match:
      macaddress: %q
    dhcp4: true
    dhcp4-overrides:
      use-routes: false
      use-dns: false
      use-hostname: false
    accept-ra: false
`, machine.mac)
	if machine.bootstrapMAC != "" {
		network += fmt.Sprintf(`  bootstrap:
    match:
      macaddress: %q
    dhcp4: true
    dhcp4-overrides:
      use-hostname: false
    optional: true
`, machine.bootstrapMAC)
	}
	return network
}

func workerCloudConfig(boot []byte) (string, error) {
	var data strings.Builder
	data.WriteString("write_files:\n")
	writeFile := func(path, mode string, content []byte) {
		fmt.Fprintf(&data, "  - path: %s\n    permissions: '%s'\n    encoding: b64\n    content: %s\n", path, mode, base64.StdEncoding.EncodeToString(content))
	}
	const fixtureDir = "/var/lib/libvirt/images/runner-smoke/"
	for _, file := range []struct{ name, path, mode string }{
		{"fixture.sh", "/usr/local/bin/runner-smoke-fixture", "0755"},
		{"check.sh", "/usr/local/bin/runner-check", "0755"},
		{"nested.xml", fixtureDir + "nested.xml", "0644"},
		{"Dockerfile", fixtureDir + "Dockerfile", "0644"},
	} {
		contents, err := guestFiles.ReadFile("smoke/" + file.name)
		if err != nil {
			return "", err
		}
		writeFile(file.path, file.mode, contents)
	}
	writeFile(fixtureDir+"boot.img", "0644", boot)
	return data.String(), nil
}

func appendKnownHost(path, entry string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(entry)
	return err
}

func (g *guestAccess) run(ctx context.Context, machine Machine, remote string) (string, error) {
	return g.runInput(ctx, machine, nil, remote)
}

func (g *guestAccess) runInput(ctx context.Context, machine Machine, input io.Reader, remote string) (string, error) {
	return g.command(ctx, input, "ssh", g.sshArgs(machine, remote)...)
}

func (g *guestAccess) sshArgs(machine Machine, remote string) []string {
	return []string{"-F", "/dev/null", "-i", g.key,
		"-o", "UserKnownHostsFile=" + g.knownHosts,
		"-o", "StrictHostKeyChecking=yes", "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
		"-o", "ConnectTimeout=3", "-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=2",
		"runner@" + machine.ip, remote}
}

func (g *guestAccess) wait(ctx context.Context, machine Machine) (warning string, err error) {
	for {
		if _, err := g.run(ctx, machine, "true"); err == nil {
			out, err := g.run(ctx, machine, "cloud-init status --wait --long")
			var status *exec.ExitError
			if errors.As(err, &status) && status.ExitCode() == 2 {
				// cloud-init completed with recoverable errors. Each smoke stage
				// checks the guest capabilities it needs after initialization.
				return strings.TrimSpace(out), nil
			}
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("%s did not become reachable over SSH: %w", machine.name, ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}
