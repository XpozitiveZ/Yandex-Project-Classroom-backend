package vm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"Classroom/Runner/internal/config"
)

const minGuestDiskSize = 12 << 30

type Run struct {
	libvirt
	dir       string
	guests    *guestAccess
	domains   []string
	pairID    string
	bootNetID string
	policy    *networkPolicy
	log       *log.Logger
	closed    bool
}

func Open(ctx context.Context, logger *log.Logger, purpose string) (_ *Run, err error) {
	return open(ctx, logger, purpose, true, false)
}

func OpenAttempt(ctx context.Context, logger *log.Logger, internet bool) (*Run, error) {
	return open(ctx, logger, "attempt", internet, true)
}

func open(ctx context.Context, logger *log.Logger, purpose string, internet, filter bool) (_ *Run, err error) {
	v := libvirt{command: runCommand}
	if err := v.requireIdle(ctx); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(config.WorkDir, 0755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(config.WorkDir, purpose+"-")
	if err != nil {
		return nil, err
	}
	r := &Run{libvirt: v, dir: dir, log: logger}
	defer func() {
		if err != nil {
			err = errors.Join(err, r.Close())
		}
	}()
	if err := os.Chmod(dir, 0755); err != nil {
		return nil, err
	}
	r.guests, err = newGuestAccess(ctx, v.command, dir)
	if err != nil {
		return nil, err
	}
	var pairBridge, natBridge string
	if filter {
		id, err := newUUID()
		if err != nil {
			return nil, err
		}
		id = strings.ReplaceAll(id, "-", "")
		pairBridge = "clrp" + id[:10]
		if internet {
			natBridge = "clrn" + id[:10]
		}
		r.policy = &networkPolicy{table: "classroom_attempt_" + id, pair: pairBridge, nat: natBridge}
	}
	if err := r.createNetwork(ctx, &r.pairID, false, pairBridge); err != nil {
		return nil, err
	}
	if internet {
		if err := r.createNetwork(ctx, &r.bootNetID, true, natBridge); err != nil {
			return nil, err
		}
	}
	if r.policy != nil {
		if err := r.policy.apply(ctx, v.command); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// RequireIdle also catches guest domains left behind by a crashed process.
func RequireIdle(ctx context.Context) error {
	return (libvirt{command: runCommand}).requireIdle(ctx)
}

func (v libvirt) requireIdle(ctx context.Context) error {
	domains, err := v.run(ctx, "list", "--all", "--name")
	if err != nil {
		return err
	}
	if containsLine(domains, "worker") || containsLine(domains, "checker") {
		return errors.New("libvirt already contains a domain named worker or checker")
	}
	return nil
}

func (r *Run) Dir() string { return r.dir }

func (r *Run) Close() error {
	if r.closed {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	var err error
	for i := len(r.domains) - 1; i >= 0; i-- {
		err = errors.Join(err, r.remove(ctx, "domain", r.domains[i]))
	}
	err = errors.Join(err, r.remove(ctx, "network", r.bootNetID), r.remove(ctx, "network", r.pairID))
	if err == nil && r.policy != nil {
		err = r.policy.remove(ctx, r.command)
	}
	if r.guests != nil {
		r.guests.close()
	}
	if err == nil {
		err = os.RemoveAll(r.dir)
	}
	if err != nil {
		// Cleanup has its own deadline, independent of the operation verdict.
		return fmt.Errorf("cleanup of %s: %v", r.dir, err)
	}
	r.closed = true
	return nil
}

func (r *Run) createNetwork(ctx context.Context, id *string, bootstrap bool, bridge string) error {
	var err error
	*id, err = newUUID()
	if err != nil {
		return err
	}
	config := filepath.Join(r.dir, *id+".xml")
	if err := os.WriteFile(config, []byte(networkXML(*id, bootstrap, bridge)), 0600); err != nil {
		return err
	}
	_, err = r.run(ctx, "net-create", config)
	return err
}

func (r *Run) DisconnectBootstrap(ctx context.Context, worker Machine) error {
	if _, err := r.run(ctx, "detach-interface", worker.id, "network", "--mac", worker.bootstrapMAC, "--live"); err != nil {
		return err
	}
	if err := r.remove(ctx, "network", r.bootNetID); err != nil {
		return err
	}
	r.bootNetID = ""
	return nil
}

func NewWorker(internet bool) Machine {
	worker := Machine{name: "worker", ip: workerIP, mac: workerMAC, cpus: 2, memoryMiB: 1536}
	if internet {
		worker.bootstrapMAC = workerBootMAC
	}
	return worker
}

func NewChecker(bootstrap bool) Machine {
	checker := Machine{name: "checker", ip: checkerIP, mac: checkerMAC, cpus: 1, memoryMiB: 768}
	if bootstrap {
		checker.bootstrapMAC = checkerBootMAC
	}
	return checker
}

func (r *Run) Start(ctx context.Context, machine *Machine, disk string, boot []byte) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	machine.id = id
	seed, err := r.guests.makeSeed(ctx, *machine, r.dir, boot)
	if err != nil {
		return err
	}
	config := filepath.Join(r.dir, machine.name+".xml")
	if err := os.WriteFile(config, []byte(domainXML(*machine, disk, seed)), 0600); err != nil {
		return err
	}
	// Retain the UUID even if the client loses its connection during creation.
	r.domains = append(r.domains, id)
	if _, err := r.run(ctx, "create", config); err != nil {
		return err
	}
	r.log.Printf("started %s (%s)", machine.name, machine.id)
	return nil
}

func (r *Run) Wait(ctx context.Context, machine Machine) error {
	warning, err := r.guests.wait(ctx, machine)
	if err != nil {
		return err
	}
	if warning != "" {
		r.log.Printf("%s cloud-init reported recoverable errors:\n%s", machine.name, warning)
	}
	r.log.Printf("%s is ready (%s)", machine.name, machine.id)
	return nil
}

func (r *Run) InstallWorker(ctx context.Context, worker Machine, args ...string) error {
	script, err := guestFiles.ReadFile("smoke/prepare.sh")
	if err != nil {
		return err
	}
	command := "sudo -n /bin/sh -s --"
	for _, arg := range args {
		command += " " + QuoteArgument(arg)
	}
	_, err = r.guests.runInput(ctx, worker, strings.NewReader(string(script)), command)
	return err
}

func QuoteArgument(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
}

func (r *Run) Exec(ctx context.Context, machine Machine, input io.Reader, command string) (string, error) {
	return r.guests.runInput(ctx, machine, input, command)
}

func (r *Run) Stream(ctx context.Context, machine Machine, input io.Reader, stdout, stderr io.Writer, command string) error {
	cmd := exec.CommandContext(ctx, "ssh", r.guests.sshArgs(machine, command)...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, stdout, stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (r *Run) RequireActive(ctx context.Context, machines ...Machine) error {
	active, err := r.run(ctx, "list", "--uuid")
	if err != nil {
		return err
	}
	for _, machine := range machines {
		if !containsLine(active, machine.id) {
			return errors.New("an outer VM stopped during the nested VM check")
		}
	}
	return nil
}

func (r *Run) FreezeDisk(ctx context.Context, machine Machine, path string) error {
	// Force the next instance to apply its own cloud-init metadata, SSH keys
	// and network configuration. Guest data installed by setup.sh stays on disk.
	const clean = `rm -f /home/runner/.ssh/authorized_keys /etc/ssh/ssh_host_*_key /etc/ssh/ssh_host_*_key.pub
cloud-init clean --logs --seed --machine-id --configs network
fstrim -a || true`
	if _, err := r.guests.run(ctx, machine, "sudo -n /bin/sh -ec "+QuoteArgument(clean)); err != nil {
		return err
	}
	if err := r.shutdown(ctx, machine.id); err != nil {
		return err
	}
	return os.Chmod(path, 0444)
}

func (r *Run) StageImage(ctx context.Context, base, source string) (format string, diskSize int64, err error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, errors.New("base image must be a regular file")
	}
	if _, err := r.command(ctx, nil, "cp", "--reflink=auto", "--sparse=always", "--", source, base); err != nil {
		return "", 0, err
	}
	if err := os.Chmod(base, 0444); err != nil {
		return "", 0, err
	}
	out, err := r.command(ctx, nil, "qemu-img", "info", "--output=json", base)
	if err != nil {
		return "", 0, err
	}
	var metadata struct {
		Format          string `json:"format"`
		BackingFilename string `json:"backing-filename"`
		VirtualSize     int64  `json:"virtual-size"`
		FormatSpecific  struct {
			Data struct {
				DataFile string `json:"data-file"`
			} `json:"data"`
		} `json:"format-specific"`
	}
	if err := json.Unmarshal([]byte(out), &metadata); err != nil {
		return "", 0, err
	}
	if (metadata.Format != "raw" && metadata.Format != "qcow2") || metadata.BackingFilename != "" || metadata.FormatSpecific.Data.DataFile != "" {
		return "", 0, errors.New("base image must be a standalone raw or qcow2 image")
	}
	return metadata.Format, max(metadata.VirtualSize, minGuestDiskSize), nil
}

func (r *Run) Overlay(ctx context.Context, path, backing, format string, size ...int64) error {
	args := []string{"create", "-f", "qcow2", "-F", format, "-b", backing, path}
	if len(size) > 0 {
		args = append(args, strconv.FormatInt(size[0], 10))
	}
	_, err := r.command(ctx, nil, "qemu-img", args...)
	return err
}
