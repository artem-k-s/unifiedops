#!/usr/bin/env python3
"""B-16 - частичное измерение потребления ресурсов стендовыми контейнерами (входные данные профилей).

Что делает:
  * поднимает официальные контейнеры тех же версий, что используют проверки потоков A/B
    (Zabbix 7.0 + MariaDB, GLPI 10.0.28 + MariaDB, NetBox v4.7.8 + PostgreSQL/Redis,
    Keycloak 26.8.4 dev-mode);
  * ждёт готовности каждого стенда (ограниченное окно), затем после стабилизации снимает
    фактические cgroup-метрики контейнеров: memory.current, memory.peak, cpu usage delta;
  * пишет отчёт `e0-evidence/B-16-measurement.md` и machine-readable строку в stdout.

Чего НЕ делает (и почему статус остаётся REQUIRED_PENDING):
  * не подтверждает соответствие профилям Minimal/Standard: профили включают провайдеров,
    агентов, нагрузку и ядро UnifiedOps, а утверждённых бюджетов RAM/CPU нет;
  * не выдаёт PASS: результат - только входные данные для будущих бюджетов.

Контракт run-check.sh: exit 2 (REQUIRED_PENDING) всегда.
Секретов нет: пароли эфемерные; сеть используется только для pull официальных образов.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

NETWORK = "b16-net"
SETTLE_SECONDS = float(os.environ.get("B16_SETTLE_SECONDS", "20"))
SAMPLE_SECONDS = float(os.environ.get("B16_SAMPLE_SECONDS", "10"))
READY_TIMEOUT = float(os.environ.get("B16_READY_TIMEOUT", "380"))
TOTAL_BUDGET = float(os.environ.get("B16_TOTAL_BUDGET", "520"))

ROOT = Path.cwd()
REPORT = ROOT / "e0-evidence" / "B-16-measurement.md"
REPORT_LINES: list[str] = []

DB_PASS = "b16-db-pass"
ROOT_PASS = "b16-root-pass"
NETBOX_SECRET = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
NETBOX_PEPPER = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

# Образы и версии взяты из проверок A/B (B-04, B-05, B-06, B-07) для сопоставимости.
STACKS = [
    {"name": "zabbix", "containers": ["b16-zabbix-db", "b16-zabbix-server", "b16-zabbix-web"],
     "url": "http://127.0.0.1:18080/api_jsonrpc.php",
     "images": ["zabbix/zabbix-server-mysql:7.0-ubuntu",
                "zabbix/zabbix-web-nginx-mysql:7.0-ubuntu", "mariadb:10.11"]},
    {"name": "glpi", "containers": ["b16-glpi-db", "b16-glpi"],
     "url": "http://127.0.0.1:18081/",
     "images": ["glpi/glpi:10.0.28", "mariadb:10.11"]},
    {"name": "netbox", "containers": ["b16-netbox-pg", "b16-netbox-redis", "b16-netbox"],
     "url": "http://127.0.0.1:18082/api/",
     "images": ["netboxcommunity/netbox:v4.7.8", "postgres:16-alpine", "redis:7-alpine"]},
    {"name": "keycloak", "containers": ["b16-keycloak"],
     "url": "http://127.0.0.1:18083/realms/master",
     "images": ["keycloak/keycloak:26.8.4"]},
]


def log(message: str) -> None:
    line = f"[{time.strftime('%H:%M:%S')}] {message}"
    print(line, flush=True)
    REPORT_LINES.append(line)


def run(args: list[str], timeout: float = 120) -> subprocess.CompletedProcess:
    return subprocess.run(args, capture_output=True, text=True, encoding="utf-8",
                          errors="replace", timeout=timeout)


def try_run(args: list[str], timeout: float = 120) -> tuple[int, str]:
    try:
        proc = run(args, timeout=timeout)
        return proc.returncode, proc.stdout
    except (subprocess.TimeoutExpired, OSError) as error:
        return 1, str(error)


def docker_available() -> bool:
    if shutil.which("docker") is None:
        return False
    code, _ = try_run(["docker", "info"], timeout=30)
    return code == 0


def pull(image: str) -> bool:
    for attempt in range(3):
        code, _ = try_run(["docker", "pull", image], timeout=300)
        if code == 0:
            return True
        time.sleep(3 + attempt * 2)
    return False


def cleanup() -> None:
    for stack in STACKS:
        for name in stack["containers"]:
            try_run(["docker", "rm", "-f", name], timeout=60)
    try_run(["docker", "network", "rm", NETWORK], timeout=60)


def stack_commands(stack: dict) -> list[list[str]]:
    name = stack["name"]
    net = ["--network", NETWORK]
    if name == "zabbix":
        return [
            ["docker", "run", "-d", "--name", "b16-zabbix-db", *net,
             "-e", "MARIADB_DATABASE=zabbix", "-e", "MARIADB_USER=zabbix",
             "-e", f"MARIADB_PASSWORD={DB_PASS}", "-e", f"MARIADB_ROOT_PASSWORD={ROOT_PASS}",
             "mariadb:10.11"],
            ["docker", "run", "-d", "--name", "b16-zabbix-server", *net,
             "-e", "DB_SERVER_HOST=b16-zabbix-db", "-e", "MYSQL_DATABASE=zabbix",
             "-e", "MYSQL_USER=zabbix", "-e", f"MYSQL_PASSWORD={DB_PASS}",
             "-e", f"MYSQL_ROOT_PASSWORD={ROOT_PASS}",
             "zabbix/zabbix-server-mysql:7.0-ubuntu"],
            ["docker", "run", "-d", "--name", "b16-zabbix-web", *net, "-p", "18080:8080",
             "-e", "DB_SERVER_HOST=b16-zabbix-db", "-e", "MYSQL_DATABASE=zabbix",
             "-e", "MYSQL_USER=zabbix", "-e", f"MYSQL_PASSWORD={DB_PASS}",
             "-e", f"MYSQL_ROOT_PASSWORD={ROOT_PASS}",
             "-e", "ZBX_SERVER_HOST=b16-zabbix-server", "-e", "PHP_TZ=UTC",
             "zabbix/zabbix-web-nginx-mysql:7.0-ubuntu"],
        ]
    if name == "glpi":
        return [
            ["docker", "run", "-d", "--name", "b16-glpi-db", *net,
             "-e", "MARIADB_DATABASE=glpi", "-e", "MARIADB_USER=glpi",
             "-e", f"MARIADB_PASSWORD={DB_PASS}", "-e", f"MARIADB_ROOT_PASSWORD={ROOT_PASS}",
             "mariadb:10.11"],
            ["docker", "run", "-d", "--name", "b16-glpi", *net, "-p", "18081:80",
             "-e", "GLPI_DB_HOST=b16-glpi-db", "-e", "GLPI_DB_PORT=3306",
             "-e", "GLPI_DB_NAME=glpi", "-e", "GLPI_DB_USER=glpi",
             "-e", f"GLPI_DB_PASSWORD={DB_PASS}", "-e", "GLPI_CRONTAB_ENABLED=0",
             "glpi/glpi:10.0.28"],
        ]
    if name == "netbox":
        return [
            ["docker", "run", "-d", "--name", "b16-netbox-pg", *net,
             "-e", "POSTGRES_DB=netbox", "-e", "POSTGRES_USER=netbox",
             "-e", f"POSTGRES_PASSWORD={DB_PASS}", "postgres:16-alpine"],
            ["docker", "run", "-d", "--name", "b16-netbox-redis", *net, "redis:7-alpine"],
            ["docker", "run", "-d", "--name", "b16-netbox", *net, "-p", "18082:8000",
             "-e", "DB_HOST=b16-netbox-pg", "-e", "DB_NAME=netbox", "-e", "DB_USER=netbox",
             "-e", f"DB_PASSWORD={DB_PASS}",
             "-e", "REDIS_HOST=b16-netbox-redis", "-e", "REDIS_PORT=6379",
             "-e", "REDIS_DATABASE=0", "-e", "REDIS_CACHE_HOST=b16-netbox-redis",
             "-e", "REDIS_CACHE_PORT=6379", "-e", "REDIS_CACHE_DATABASE=1",
             "-e", "MAX_DB_WAIT_TIME=180", "-e", "REDIS_WAIT_TIMEOUT=120",
             "-e", f"SECRET_KEY={NETBOX_SECRET}", "-e", f"API_TOKEN_PEPPER_1={NETBOX_PEPPER}",
             "-e", "ALLOWED_HOSTS=*", "-e", "SKIP_SUPERUSER=true",
             "netboxcommunity/netbox:v4.7.8"],
        ]
    return [["docker", "run", "-d", "--name", "b16-keycloak", *net, "-p", "18083:8080",
             "keycloak/keycloak:26.8.4", "start-dev", "--http-port=8080"]]


def start_stack(stack: dict) -> None:
    for command in stack_commands(stack):
        code, _ = try_run(command, timeout=150)
        if code != 0:
            raise RuntimeError(f"command failed: {' '.join(command[:6])}...")


def http_code(url: str) -> int:
    code, out = try_run(["curl", "-s", "-o", "/dev/null", "-w", "%{http_code}",
                         "--max-time", "5", url], timeout=20)
    if code != 0:
        return 0
    try:
        return int(out.strip() or 0)
    except ValueError:
        return 0


def stack_ready(stack: dict) -> bool:
    # Любой HTTP-ответ означает, что стенд уже слушает (даже 4xx/5xx при незавершённой
    # инициализации): для измерения памяти/CPU важно, что процесс поднялся и стабилизировался.
    code = http_code(stack["url"])
    return 200 <= code <= 599


def container_pid(name: str) -> int:
    code, out = try_run(["docker", "inspect", "-f", "{{.State.Pid}}", name], timeout=30)
    if code != 0:
        return 0
    try:
        return int(out.strip())
    except ValueError:
        return 0


def cgroup_path(pid: int) -> Path | None:
    try:
        content = Path(f"/proc/{pid}/cgroup").read_text(encoding="utf-8", errors="replace")
    except OSError:
        return None
    for line in content.splitlines():
        if line.startswith("0::"):
            rel = line[3:].strip().lstrip("/")
            return Path("/sys/fs/cgroup") / rel
    return None


def cgroup_sample(name: str) -> dict | None:
    pid = container_pid(name)
    if not pid:
        return None
    base = cgroup_path(pid)
    if base is None:
        return None
    try:
        memory_current = int((base / "memory.current").read_text().strip())
    except (OSError, ValueError):
        return None
    memory_peak = None
    for candidate in ("memory.peak", "memory.max_usage_in_bytes"):
        try:
            memory_peak = int((base / candidate).read_text().strip())
            break
        except (OSError, ValueError):
            continue
    cpu_usec = None
    try:
        for line in (base / "cpu.stat").read_text().splitlines():
            if line.startswith("usage_usec"):
                cpu_usec = int(line.split()[1])
                break
    except (OSError, ValueError):
        cpu_usec = None
    return {"memory_current": memory_current, "memory_peak": memory_peak,
            "cpu_usec": cpu_usec, "source": "cgroup-v2"}


def stats_sample(name: str) -> dict | None:
    code, out = try_run(["docker", "stats", "--no-stream", "--format", "{{json .}}", name],
                        timeout=60)
    if code != 0 or not out.strip():
        return None
    try:
        data = json.loads(out.strip().splitlines()[-1])
    except json.JSONDecodeError:
        return None
    units = {"B": 1, "KiB": 1024, "MiB": 1024 ** 2, "GiB": 1024 ** 3, "kB": 1024,
             "MB": 1024 ** 2, "GB": 1024 ** 3, "TiB": 1024 ** 4}
    usage = str(data.get("MemUsage", "")).split("/")[0].strip()
    memory_current = None
    if " " in usage:
        value, unit = usage.split(" ", 1)
        try:
            memory_current = int(float(value) * units.get(unit.strip(), 1))
        except ValueError:
            memory_current = None
    cpu_pct = None
    try:
        cpu_pct = float(str(data.get("CPUPerc", "")).strip().rstrip("%"))
    except ValueError:
        cpu_pct = None
    return {"memory_current": memory_current, "memory_peak": None, "cpu_usec": None,
            "cpu_pct": cpu_pct, "source": "docker-stats"}


def measure_all(containers: list[str]) -> list[dict]:
    first = {name: (cgroup_sample(name) or stats_sample(name)) for name in containers}
    time.sleep(SAMPLE_SECONDS)
    second = {name: (cgroup_sample(name) or stats_sample(name)) for name in containers}
    samples = []
    for name in containers:
        a, b = first.get(name), second.get(name)
        if a is None or b is None:
            samples.append({"container": name, "source": "unavailable",
                            "mem_current_bytes": None, "mem_peak_bytes": None,
                            "cpu_cores_avg": None})
            continue
        if b["source"] == "cgroup-v2" and a["source"] == "cgroup-v2":
            cpu_cores = None
            if a.get("cpu_usec") is not None and b.get("cpu_usec") is not None:
                delta = (b["cpu_usec"] - a["cpu_usec"]) / 1e6
                cpu_cores = delta / SAMPLE_SECONDS
            samples.append({"container": name, "source": "cgroup-v2",
                            "mem_current_bytes": b["memory_current"],
                            "mem_peak_bytes": b["memory_peak"],
                            "cpu_cores_avg": cpu_cores})
        else:
            samples.append({"container": name, "source": "docker-stats",
                            "mem_current_bytes": b["memory_current"],
                            "mem_peak_bytes": None,
                            "cpu_cores_avg": (b["cpu_pct"] / 100.0
                                              if b.get("cpu_pct") is not None else None)})
    return samples


def image_digest(image: str) -> str:
    code, out = try_run(["docker", "image", "inspect", "-f", "{{index .RepoDigests 0}}", image],
                        timeout=60)
    return out.strip() if code == 0 else ""


def mib(value: int | None) -> str:
    return "n/a" if value is None else f"{value / 1024 / 1024:.1f}"


def cores(value: float | None) -> str:
    return "n/a" if value is None else f"{value:.3f}"


def write_report(payload: dict | None) -> None:
    lines = ["# B-16 - частичное измерение ресурсов (входные данные для профилей)", ""]
    lines += REPORT_LINES
    lines += ["", "## Ограничения", "",
              "- контейнеры простаивают: нет нагрузки, агентов и ядра UnifiedOps;",
              "- профили Minimal/Standard включают провайдеров и агентов, которых здесь нет;",
              "- утверждённых бюджетов RAM/CPU нет, поэтому это входные данные, а не PASS;",
              "- статус проверки остаётся REQUIRED_PENDING."]
    if payload is not None:
        lines += ["", "## Машиночитаемые данные", "", "```json",
                  json.dumps(payload, ensure_ascii=False, indent=1), "```"]
    REPORT.parent.mkdir(parents=True, exist_ok=True)
    REPORT.write_text("\n".join(lines) + "\n", encoding="utf-8")


def main() -> int:
    started = time.time()
    log("B-16: partial resource measurement (stand containers, cgroup metrics)")
    log("B-16: this is input data for profile budgets, NOT a profile PASS")

    if not docker_available():
        log("B-16: docker is not available; measurement cannot run")
        write_report(None)
        print("B-16: REQUIRED_PENDING - docker unavailable, измерений нет")
        return 2

    cleanup()
    try_run(["docker", "network", "create", NETWORK], timeout=60)

    images = sorted({image for stack in STACKS for image in stack["images"]})
    log(f"B-16: pulling {len(images)} official images")
    with ThreadPoolExecutor(max_workers=6) as pool:
        results = list(pool.map(pull, images))
    pulled = dict(zip(images, results))
    for image, ok in pulled.items():
        log(f"B-16: pull {'ok' if ok else 'FAILED'} {image}")
    digests = {image: image_digest(image) for image in images if pulled[image]}

    started_stacks: list[dict] = []
    for stack in STACKS:
        if not all(pulled[image] for image in stack["images"]):
            log(f"B-16: stack {stack['name']} skipped (image unavailable)")
            continue
        try:
            start_stack(stack)
            started_stacks.append(stack)
            log(f"B-16: stack {stack['name']} started")
        except (RuntimeError, subprocess.TimeoutExpired) as error:
            log(f"B-16: stack {stack['name']} failed to start: {error}")

    ready: dict[str, float] = {}
    wait_start = time.time()
    while time.time() - wait_start < READY_TIMEOUT and len(ready) < len(started_stacks):
        for stack in started_stacks:
            if stack["name"] not in ready and stack_ready(stack):
                ready[stack["name"]] = time.time() - wait_start
                log(f"B-16: stack {stack['name']} ready in {ready[stack['name']]:.0f}s")
        if len(ready) < len(started_stacks):
            time.sleep(5)
    for stack in started_stacks:
        if stack["name"] not in ready:
            log(f"B-16: stack {stack['name']} NOT ready within {READY_TIMEOUT:.0f}s "
                f"(containers not counted as measured; last HTTP code {http_code(stack['url'])})")

    running = set(try_run(["docker", "ps", "--format", "{{.Names}}"], timeout=60)[1].split())
    containers = [name for stack in started_stacks if stack["name"] in ready
                  for name in stack["containers"] if name in running]
    excluded = [name for stack in started_stacks if stack["name"] not in ready
                for name in stack["containers"] if name in running]
    if excluded:
        log(f"B-16: excluded from measurement (stand not ready): {', '.join(excluded)}")
    time.sleep(SETTLE_SECONDS)
    if time.time() - started > TOTAL_BUDGET:
        log(f"B-16: total budget {TOTAL_BUDGET:.0f}s exceeded before sampling; "
            f"sampling limited to the first container")
        containers = containers[:1]

    samples = measure_all(containers)
    log("B-16: measured (idle, no load, single cloud runner):")
    log(f"{'container':22} {'mem_now_MiB':>11} {'mem_peak_MiB':>12} {'cpu_cores':>9} {'source':>12}")
    for sample in samples:
        log(f"{sample['container']:22} {mib(sample['mem_current_bytes']):>11} "
            f"{mib(sample['mem_peak_bytes']):>12} {cores(sample['cpu_cores_avg']):>9} "
            f"{sample['source']:>12}")
    log("B-16: stand images (as pulled, digest recorded for provenance):")
    for image in images:
        log(f"B-16:   {image} -> {digests.get(image) or 'not pulled'}")

    payload = {
        "schema_version": 1,
        "check": "B-16",
        "kind": "partial-resource-measurement",
        "measured_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "ready_seconds": {name: round(value, 1) for name, value in ready.items()},
        "not_ready": [stack["name"] for stack in started_stacks if stack["name"] not in ready],
        "settle_seconds": SETTLE_SECONDS,
        "sample_seconds": SAMPLE_SECONDS,
        "samples": samples,
        "images": digests,
        "caveats": [
            "idle containers on a shared 4-vCPU cloud runner: no load, no agents, no UnifiedOps core",
            "profile Minimal/Standard include providers and agents that are not measured here",
            "no approved RAM/CPU budgets: this is input data, not a PASS",
        ],
    }
    write_report(payload)
    print("B-16-MEASUREMENT-JSON: " + json.dumps(payload, ensure_ascii=False))
    print("B-16: REQUIRED_PENDING - стендовые контейнеры измерены; бюджеты профилей Minimal/Standard не утверждены")
    log(f"B-16: total elapsed {time.time() - started:.0f}s")
    return 2


if __name__ == "__main__":
    exit_code = 2
    try:
        exit_code = main()
    except Exception as error:  # noqa: BLE001 - измерение не должно падать не по контракту
        log(f"B-16: measurement error: {error}")
        write_report(None)
        print(f"B-16: REQUIRED_PENDING - измерение не выполнено: {error}")
        exit_code = 2
    finally:
        cleanup()
    sys.exit(exit_code)
