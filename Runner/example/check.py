#!/usr/bin/env python3
"""Проверка Cloud Maker для решения cloud-project-1.

Runner: передайте prepare.sh как setup_script и этот файл как check_script.
Пакеты worker: make. Worker image: resolute-server-cloudimg-amd64.img.
Профиль nat нужен сборке Docker-образов решения, если они ещё не собраны.

Полная проверка в отдельной Ubuntu ВМ с nested KVM и копией решения:
    sudo bash Runner/example/prepare.sh --worker
    sudo python3 Runner/example/check.py --worker /path/to/cloud-project-1

Режим --worker сам запускает make start и выполняет скрипт очистки решения.
"""

import argparse
import http.client
import http.server
import ipaddress
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile
import textwrap
import threading
import time
import xml.etree.ElementTree as ET


IMAGE_DIR = Path("/var/lib/libvirt/images/clouds/images")
IMAGE_FILE = IMAGE_DIR / "resolute-server-cloudimg-amd64.img"
DESCRIPTION = "Cloud Maker teacher check"
VM_RAM = 768
MAX_VCPUS = 4
MAX_RAM_MB = 4096
MAX_SCORE = 20


class CheckError(Exception):
    pass


class HTTPStatusError(CheckError):
    def __init__(self, status, payload, message):
        super().__init__(message)
        self.status = status
        self.payload = payload


class MissingWorkerImage(Exception):
    pass


def require(condition, message):
    if not condition:
        raise CheckError(message)


def emit(event, **fields):
    print(json.dumps({"event": event, **fields}), flush=True)


def log(message):
    print(message, file=sys.stderr, flush=True)


def eventually(probe, *, seconds=45):
    deadline = time.monotonic() + seconds
    while True:
        try:
            return probe()
        except CheckError:
            if time.monotonic() >= deadline:
                raise
        time.sleep(1)


def command(*args, cwd=None, env=None, timeout=30):
    try:
        return subprocess.run(
            args, cwd=cwd, env=env, timeout=timeout, check=True,
            capture_output=True, text=True, encoding="utf-8", errors="replace",
        ).stdout.strip()
    except subprocess.CalledProcessError as error:
        output = (error.stderr or error.stdout or "").strip()[-1500:]
        raise CheckError(f"{args[0]} завершился с кодом {error.returncode}. {output}") from error
    except (OSError, subprocess.TimeoutExpired) as error:
        raise CheckError(str(error)) from error


class BootProbe(http.server.ThreadingHTTPServer):
    """Принимает одноразовое подтверждение загрузки от cloud-init гостя."""

    def __init__(self, address, hostname, public_key):
        self.marker = secrets.token_hex(16)
        self.expected = {"marker": self.marker, "hostname": hostname, "key_installed": True}
        self.received = threading.Event()
        self.public_key = public_key
        super().__init__((address, 0), BootHandler)

    def user_data(self):
        address, port = self.server_address
        public_key = " ".join(self.public_key.split()[:2])
        code = textwrap.dedent(f"""\
            import json
            from pathlib import Path
            import socket
            from urllib.request import Request, urlopen
            keys = Path("/home/ubuntu/.ssh/authorized_keys").read_text().splitlines()
            payload = {{
                "marker": Path("/run/cloud-maker-marker").read_text().strip(),
                "hostname": socket.gethostname(),
                "key_installed": any(line.startswith({public_key!r} + " ") or
                                     line == {public_key!r} for line in keys),
            }}
            request = Request("http://{address}:{port}/{self.marker}", json.dumps(payload).encode(),
                              {{"Content-Type": "application/json"}})
            with urlopen(request, timeout=8) as response:
                response.read()
            """)
        # JSON-строки и списки здесь также являются корректными YAML-значениями.
        return (
            "#cloud-config\n"
            f"hostname: {json.dumps(self.expected['hostname'])}\n"
            "preserve_hostname: false\n"
            "users: [default]\n"
            f"ssh_authorized_keys: {json.dumps([self.public_key])}\n"
            "write_files:\n"
            "  - path: /run/cloud-maker-marker\n"
            f"    content: {json.dumps(self.marker)}\n"
            "runcmd:\n"
            f"  - {json.dumps(['python3', '-c', code])}\n"
        )

    def get_request(self):
        connection, address = super().get_request()
        connection.settimeout(4)
        return connection, address


class BootHandler(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        status = 400
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if self.path == "/" + self.server.marker and 0 < length <= 2048:
                if json.loads(self.rfile.read(length)) == self.server.expected:
                    self.server.received.set()
                    status = 204
        except (ValueError, OSError):
            pass
        self.send_response(status)
        self.end_headers()

    def log_message(self, _format, *args):
        pass


class CloudMaker:
    def __init__(self, worker, keys, checkout=None):
        self.worker = worker
        self.checkout = checkout
        self.keys = keys
        self.key = keys / "id_ed25519"
        command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", self.key)
        self.public_key = (keys / "id_ed25519.pub").read_text(encoding="utf-8").strip()
        suffix = secrets.token_hex(4)
        self.image = f"cm-img-{suffix}"
        self.vm = f"cm-vm-{suffix}"
        self.cloud_vm = f"cm-init-{suffix}"
        self.cleanup_vm = f"cm-clean-{suffix}"
        self.image_path = IMAGE_DIR / f"{self.image}.img" if checkout else IMAGE_FILE
        self.registered = False
        self.vms = set()
        self.owns_project = False

    def api(self, method, path, body=None, *, status=200, timeout=15):
        data = json.dumps(body).encode("utf-8") if body is not None else None
        headers = {"Content-Type": "application/json"} if data is not None else {}
        connection = http.client.HTTPConnection(self.worker, timeout=timeout)
        try:
            connection.request(method, path, body=data, headers=headers)
            response = connection.getresponse()
            payload = response.read(1024 * 1024 + 1)
        except (OSError, http.client.HTTPException) as error:
            raise CheckError(f"{method} {path}: {error}") from error
        finally:
            connection.close()

        expected = (status,) if isinstance(status, int) else status
        if response.status not in expected:
            raise HTTPStatusError(
                response.status, payload[:300],
                f"{method} {path}: HTTP {response.status}, ожидался {expected}. "
                f"{payload[:300].decode('utf-8', errors='replace')}",
            )
        if not payload or response.status == 404:
            return None
        require(len(payload) <= 1024 * 1024, f"{method} {path}: слишком большой ответ")
        try:
            return json.loads(payload)
        except (ValueError, UnicodeError) as error:
            raise CheckError(f"{method} {path}: ожидался JSON") from error

    def wait_api(self):
        def healthy():
            require(self.api("GET", "/health", timeout=3) == {"status": "ok"},
                    "/health не вернул status=ok")

        eventually(healthy, seconds=45)

    def project(self, *args, **kwargs):
        return command(*args, cwd=self.checkout, **kwargs)

    def virsh(self, *args):
        return command("virsh", "-c", "qemu:///system", *args,
                       env={**os.environ, "LC_ALL": "C"})

    def domain(self, name):
        try:
            return ET.fromstring(self.virsh("dumpxml", name))
        except ET.ParseError as error:
            raise CheckError(f"Некорректный XML домена {name}") from error

    def domain_state(self, name, state):
        actual = self.virsh("domstate", name)
        require(actual == state, f"Домен {name}: {actual}, ожидалось {state}")

    def start_project(self):
        self.owns_project = True
        self.project("make", "start", timeout=480)
        self.wait_api()

    def stage_worker_image(self):
        require(IMAGE_FILE.is_file(), f"Образ для проверки отсутствует: {IMAGE_FILE}")
        domains = self.virsh("list", "--all", "--name").splitlines()
        require(
            not any(name == "base-vm" or name.startswith("vm-") for name in domains),
            "Нужна отдельная ВМ без существующих доменов base-vm и vm-*",
        )
        command("cp", "--reflink=auto", "--sparse=always", "--", IMAGE_FILE, self.image_path)

    def ensure_image(self):
        if self.registered:
            return
        try:
            self.api("POST", "/images", {
                "name": self.image, "path": self.image_path.as_posix(), "description": DESCRIPTION,
            }, status=201)
        except HTTPStatusError as error:
            if self.checkout is None and error.status == 400:
                try:
                    detail = json.loads(error.payload)
                except ValueError:
                    detail = None
                if detail == {"detail": "file not found"}:
                    raise MissingWorkerImage(
                        f"Образ для проверки отсутствует: {self.image_path.as_posix()}. "
                        f"В настройках лабораторной укажите worker_image={self.image_path.name}."
                    ) from error
            raise
        self.registered = True

    def check_images(self):
        self.ensure_image()
        images = self.api("GET", "/images")
        require(isinstance(images, list), "GET /images должен возвращать список")
        image = next((item for item in images if isinstance(item, dict)
                      and item.get("name") == self.image), {})
        require(image.get("path") == self.image_path.as_posix(), "Путь зарегистрированного образа потерян")
        require(image.get("description") == DESCRIPTION, "Описание образа потеряно")
        require(image.get("status", "ready") == "ready", "Зарегистрированный образ недоступен")
        self.api("POST", "/images", {
            "name": self.image, "path": self.image_path.as_posix(), "description": DESCRIPTION,
        }, status=409)

    def vm_body(self, name, **overrides):
        return {
            "name": name, "image": self.image, "cpus": 1, "ram_mb": VM_RAM, "disk_gb": 10,
            "hostname": name, "ssh_key": self.public_key, **overrides,
        }

    def create_vm(self, name, **overrides):
        self.ensure_image()
        self.vms.add(name)
        self.api("POST", "/vms", self.vm_body(name, **overrides), status=201, timeout=40)

    def ensure_vm(self):
        if self.vm in self.vms:
            found = self.api("GET", f"/vms/{self.vm}", status=(200, 404))
            if found is not None:
                if isinstance(found, dict) and found.get("state") == "stopped":
                    self.api("POST", f"/vms/{self.vm}/start")
                return self.wait_vm(self.vm, "running")
        self.create_vm(self.vm)
        return self.wait_vm(self.vm, "running")

    def wait_vm(self, name, state, *, needs_ip=False):
        def check():
            vm = self.api("GET", f"/vms/{name}", timeout=5)
            require(isinstance(vm, dict) and vm.get("state") == state,
                    f"{name}: ожидалось состояние {state}")
            if needs_ip:
                try:
                    ipaddress.IPv4Address(vm.get("ip"))
                except (ipaddress.AddressValueError, TypeError) as error:
                    raise CheckError(f"{name}: ВМ не получила IPv4") from error
            return vm

        return eventually(check, seconds=90 if needs_ip else 45)

    def delete_vm(self, name, *, required=True):
        self.api("DELETE", f"/vms/{name}", status=200 if required else (200, 404))
        self.api("GET", f"/vms/{name}", status=404)
        self.vms.discard(name)

    def check_lifecycle(self):
        self.ensure_vm()
        path = f"/vms/{self.vm}"
        listed = self.api("GET", "/vms")
        require(isinstance(listed, list) and any(isinstance(vm, dict)
                and vm.get("name") == self.vm for vm in listed), "ВМ отсутствует в GET /vms")
        self.wait_vm(self.vm, "running", needs_ip=True)
        self.api("POST", path + "/stop?force=true")
        self.wait_vm(self.vm, "stopped")
        self.api("POST", path + "/start")
        self.wait_vm(self.vm, "running")
        self.delete_vm(self.vm)

    def check_quotas(self):
        # Одна ВМ уже занимает часть лимита. Каждый запрос отдельно вписывается
        # в квоту, но превышает её в сумме с работающей ВМ по одному ресурсу.
        self.ensure_vm()
        failures = []
        for resource, overrides in (("vcpu", {"cpus": MAX_VCPUS}),
                                    ("ram", {"ram_mb": MAX_RAM_MB})):
            name = f"{self.vm}-{resource}"
            self.vms.add(name)
            try:
                reply = self.api("POST", "/vms", self.vm_body(name, **overrides), status=409)
                require(isinstance(reply, dict) and "quota" in str(reply.get("detail", "")).lower(),
                        f"Квота {resource}: в ответе отсутствует причина отказа")
                self.api("GET", f"/vms/{name}", status=404)
                self.vms.discard(name)
            except CheckError as error:
                failures.append(str(error))
                self.best_effort(self.delete_vm, name, required=False)
        require(not failures, " / ".join(failures))

    def ssh_hostname(self, address, name):
        return command(
            "ssh", "-F", "/dev/null", "-i", self.key, "-o", "BatchMode=yes",
            "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=accept-new",
            "-o", f"UserKnownHostsFile={self.keys / 'known_hosts'}",
            "-o", f"HostKeyAlias={name}", "-o", "ConnectTimeout=3",
            f"ubuntu@{ipaddress.IPv4Address(address)}", "hostname", timeout=8,
        )

    def check_cloud_init(self):
        if self.checkout:
            self.ensure_vm()
            vm = self.wait_vm(self.vm, "running", needs_ip=True)

            def default_config():
                require(self.ssh_hostname(vm["ip"], self.vm) == self.vm,
                        "Гость не применил отдельные параметры hostname и ssh_key")

            eventually(default_config, seconds=90)

        if self.vm in self.vms:
            self.delete_vm(self.vm, required=False)

        if self.checkout:
            network = ET.fromstring(self.virsh("net-dumpxml", "default"))
            ipv4 = next((node for node in network.findall("./ip")
                         if node.get("family", "ipv4") == "ipv4"), None)
            require(ipv4 is not None, "В сети default нет IPv4-адреса для cloud-init")
            address = ipv4.get("address")
        else:
            with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as route:
                route.connect((self.worker, 80))
                address = route.getsockname()[0]

        hostname = f"{self.cloud_vm}-guest"
        with BootProbe(address, hostname, self.public_key) as probe:
            server = threading.Thread(target=probe.serve_forever, daemon=True)
            server.start()
            try:
                self.create_vm(self.cloud_vm, hostname=hostname, user_data=probe.user_data())
                vm = self.wait_vm(self.cloud_vm, "running", needs_ip=True)
                require(probe.received.wait(120), "cloud-init не подтвердил hostname, ключ и write_files")
                if self.checkout:
                    require(self.ssh_hostname(vm["ip"], self.cloud_vm) == hostname,
                            "SSH в гостя с собственным user_data не прошёл")
            finally:
                probe.shutdown()
                server.join()
                if self.cloud_vm in self.vms:
                    self.best_effort(self.delete_vm, self.cloud_vm, required=False)

    def check_base(self):
        readme = (self.checkout / "README.md").read_text(encoding="utf-8", errors="replace")
        require("scripts/base-vm.sh" in readme and "Реализованные пункты" in readme,
                "README должен описывать базовый сценарий и реализованные пункты")
        env = {**os.environ, "LC_ALL": "C", "SSH_PUB_KEY_FILE": str(self.key) + ".pub"}
        try:
            self.project("bash", "scripts/base-vm.sh", env=env, timeout=120)
            self.domain_state("base-vm", "running")
            domain = self.domain("base-vm")
            require(domain.get("type") == "kvm" and domain.find("./devices/graphics") is None,
                    "Базовая ВМ должна работать с KVM и без графической консоли")

            def booted():
                table = self.virsh("domifaddr", "base-vm", "--source", "lease")
                for line in table.splitlines():
                    fields = line.split()
                    if len(fields) >= 4 and fields[-2] == "ipv4":
                        ip = str(ipaddress.IPv4Interface(fields[-1]).ip)
                        require(self.ssh_hostname(ip, "base-vm") == "base-vm",
                                "Базовая ВМ не применила hostname")
                        return
                raise CheckError("Базовая ВМ не получила IPv4")

            eventually(booted, seconds=150)
        finally:
            if "base-vm" in self.virsh("list", "--name").splitlines():
                self.best_effort(self.virsh, "destroy", "base-vm")

    def check_host_libvirt(self):
        self.ensure_vm()
        name = f"vm-{self.vm}"
        self.domain_state(name, "running")
        require(self.domain(name).get("type") == "kvm", f"{name} работает без KVM")
        container = self.project("docker", "compose", "ps", "-q", "clouds")
        require(container, "Контейнер clouds не запущен")
        inspect = json.loads(self.project("docker", "inspect", container))[0]
        require(inspect["State"]["Running"] and any(
            mount["Type"] == "bind"
            and Path(mount["Source"]).resolve() == Path("/run/libvirt")
            and mount["Destination"] in {"/run/libvirt", "/var/run/libvirt"}
            for mount in inspect["Mounts"]
        ), "Контейнер clouds не использует сокет libvirt хоста")

    def check_restore(self):
        self.ensure_vm()
        name = f"vm-{self.vm}"
        domain_id = self.virsh("domuuid", name)
        self.virsh("destroy", name)
        self.domain_state(name, "shut off")
        self.project("docker", "compose", "restart", "clouds", timeout=60)
        self.wait_api()
        self.wait_vm(self.vm, "running")
        self.domain_state(name, "running")
        require(self.virsh("domuuid", name) == domain_id, "Домен потерял исходный UUID")

    def check_student_script(self):
        output = self.project("bash", "scripts/check.sh", timeout=480)
        require("ВСЕ ПРОВЕРКИ ПРОЙДЕНЫ" in output, "scripts/check.sh не подтвердил проверки")

    def check_student_cleanup(self):
        self.start_project()
        images = self.api("GET", "/images")
        self.registered = any(image.get("name") == self.image for image in images)
        self.create_vm(self.cleanup_vm)
        self.wait_vm(self.cleanup_vm, "running")
        name = f"vm-{self.cleanup_vm}"
        self.domain_state(name, "running")
        files = [Path(source.get("file")) for source in self.domain(name).findall("./devices/disk/source")
                 if source.get("file")]
        require(files and all(path.is_file() for path in files), "Проверочные диски не найдены")
        container = self.project("docker", "compose", "ps", "-q", "clouds")
        require(container, "Контейнер clouds не найден перед очисткой")
        project = self.project("docker", "inspect", "--format",
                               '{{ index .Config.Labels "com.docker.compose.project" }}', container)
        self.project("bash", "scripts/cleanup.sh", timeout=90)
        require(name not in self.virsh("list", "--all", "--name").splitlines(),
                "scripts/cleanup.sh оставил домен")
        require(not any(path.exists() for path in files), "scripts/cleanup.sh оставил файлы ВМ")
        require(not self.project("docker", "compose", "ps", "-aq"),
                "scripts/cleanup.sh оставил контейнеры")
        require(not self.project("docker", "network", "ls", "-q", "--filter",
                                 f"label=com.docker.compose.project={project}"),
                "scripts/cleanup.sh оставил сеть Compose")
        self.vms.clear()
        self.registered = False
        self.owns_project = False

    @staticmethod
    def best_effort(action, *args, **kwargs):
        try:
            action(*args, **kwargs)
        except CheckError as error:
            log(f"Очистка: {error}")

    def cleanup(self):
        for name in sorted(self.vms):
            self.best_effort(self.delete_vm, name, required=False)
        if self.registered:
            self.best_effort(self.api, "DELETE", f"/images/{self.image}", status=(200, 404))
        if self.checkout:
            if self.owns_project:
                self.best_effort(self.project, "bash", "scripts/cleanup.sh", timeout=90)
            self.image_path.unlink(missing_ok=True)


def run_grade(checker):
    local = checker.checkout is not None
    tests = []
    if local:
        tests.append(("База: запуск ВМ без GUI и инструкция", 4, checker.check_base))
    tests.extend([
        ("7. Регистрация образа", 2, checker.check_images),
        ("9. Суммарные квоты CPU и RAM", 2, checker.check_quotas),
    ])
    if local:
        tests.extend([
            ("5. Контейнер управляет ВМ хоста через libvirt", 3, checker.check_host_libvirt),
            ("6. Восстановление ВМ после перезапуска", 2, checker.check_restore),
        ])
    tests.append(("2. cloud-init, hostname и SSH-ключ", 2, checker.check_cloud_init))
    tests.append(("1. Жизненный цикл ВМ через API", 2, checker.check_lifecycle))
    if local:
        tests.extend([
            ("11. Скрипт проверки решения", 2, checker.check_student_script),
            ("12. Скрипт очистки и проверка следов", 1, checker.check_student_cleanup),
        ])
    else:
        log("На checker доступны 8 баллов за API и cloud-init. "
            "База и пункты 5, 6, 11, 12 проверяются на worker.")

    emit("ready")
    score = 0
    for number, (label, points, test) in enumerate(tests, 1):
        emit("test", number=number, total=len(tests))
        try:
            test()
        except (CheckError, OSError) as error:
            log(f"{label} (0/{points}). {error}")
        else:
            score += points
            log(f"{label} ({points}/{points})")
    return score


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--worker", type=Path, metavar="CHECKOUT",
                        help="полная проверка в отдельной Linux ВМ с cloud-project-1")
    args = parser.parse_args()
    if args.worker:
        require(sys.platform == "linux" and os.geteuid() == 0,
                "Режим --worker запускается от root в отдельной Linux ВМ")
        worker = "127.0.0.1"
        checkout = args.worker.resolve()
        for path in ("README.md", "Makefile", "scripts/base-vm.sh",
                     "scripts/check.sh", "scripts/cleanup.sh"):
            require((checkout / path).is_file(), f"В репозитории отсутствует {path}")
    else:
        worker = os.environ["LAB_WORKER_HOST"]
        checkout = None
        start_file = Path(os.environ["LAB_START_FILE"])
        while not start_file.is_file():
            time.sleep(0.5)

    with tempfile.TemporaryDirectory(prefix="cloud-maker-check-") as directory:
        checker = CloudMaker(worker, Path(directory), checkout)
        try:
            if checkout:
                checker.stage_worker_image()
                checker.start_project()
            else:
                # После make start nginx и FastAPI могут ещё загружаться.
                try:
                    checker.wait_api()
                except CheckError as error:
                    log(f"API не запустился. {error}")
            score = run_grade(checker)
        finally:
            checker.cleanup()
    emit("result", score=score, max_score=MAX_SCORE)


if __name__ == "__main__":
    try:
        main()
    except (CheckError, MissingWorkerImage, OSError, KeyError) as error:
        log(str(error))
        sys.exit(1)
