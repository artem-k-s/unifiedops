#!/usr/bin/env python3
"""Негативные тесты гейта B-14 (локально, без сети и Docker).

Строит минимальную копию репозитория (LICENSE, THIRD-PARTY.md, go.mod/go.sum обоих модулей,
манифесты go-deployment) и проверяет, что гейт краснеет ровно там, где должен:
  * позитивный кейс - PASS;
  * отсутствие инвентаря, подмена лицензии продукта, дрейф версии, удалённая строка инвентаря;
  * добавление запрещённого модуля (SA/NC) и запрещённого образа;
  * инвентарь с классом SA.

Запуск: python3 scripts/e0/checks/B-14/selftest.py
"""

from __future__ import annotations

import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
ZEROS = "0" * 64


def find_repo_root() -> Path:
    for candidate in [HERE, *HERE.parents]:
        if (candidate / "THIRD-PARTY.md").is_file() and (candidate / "LICENSE").is_file():
            return candidate
    raise SystemExit("не удалось найти корень репозитория (THIRD-PARTY.md + LICENSE)")


def build_fixture(repo: Path, target: Path) -> None:
    target.mkdir(parents=True, exist_ok=True)
    for name in ("LICENSE", "THIRD-PARTY.md"):
        shutil.copy2(repo / name, target / name)
    for module in ("control-plane-go", "infra-agent-go"):
        (target / module).mkdir()
        for name in ("go.mod", "go.sum"):
            shutil.copy2(repo / module / name, target / module / name)
    deployment = target / "go-deployment"
    deployment.mkdir()
    for path in sorted((repo / "go-deployment").glob("*")):
        if path.is_file() and (path.name.startswith("Dockerfile") or path.name.endswith((".yml", ".yaml"))):
            shutil.copy2(path, deployment / path.name)


def run_gate(target: Path) -> tuple[int, str]:
    result = subprocess.run(
        [sys.executable, str(HERE / "b14.py"), str(target)],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    return result.returncode, (result.stdout or "") + (result.stderr or "")


def mutate(path: Path, old: str, new: str) -> None:
    text = path.read_text(encoding="utf-8")
    if old not in text:
        raise AssertionError(f"фикстура не содержит ожидаемый фрагмент в {path.name}: {old!r}")
    path.write_text(text.replace(old, new, 1), encoding="utf-8")


def case_product_license(target: Path) -> None:
    (target / "LICENSE").write_text(
        "MIT License\n\nPermission is hereby granted, free of charge, to any person",
        encoding="utf-8",
    )


def case_module_version_drift(target: Path) -> None:
    mutate(target / "control-plane-go" / "go.mod", "github.com/go-chi/chi/v5 v5.4.0", "github.com/go-chi/chi/v5 v5.3.0")


def case_blocked_module(target: Path) -> None:
    mutate(
        target / "control-plane-go" / "go.mod",
        "\tgithub.com/google/uuid v1.6.0",
        "\tgithub.com/google/uuid v1.6.0\n\tgithub.com/hashicorp/terraform v1.9.0",
    )


def case_blocked_image(target: Path) -> None:
    mutate(
        target / "go-deployment" / "docker-compose.monitoring.yml",
        "    image: grafana/loki:",
        f"    image: n8n/n8n:1.0.0@sha256:{ZEROS}\n    image: grafana/loki:",
    )


def case_image_without_digest(target: Path) -> None:
    mutate(
        target / "go-deployment" / "docker-compose.monitoring.yml",
        "jaegertracing/all-in-one:1.72.0@sha256:144b7028db6045b28b50c4728dd3bea14fa76ab024b64afeccec51c8cb1edd63",
        "jaegertracing/all-in-one:1.72.0",
    )


def case_inventory_sa_class(target: Path) -> None:
    mutate(
        target / "THIRD-PARTY.md",
        "| `grafana/loki` | `3.5.1` | `a74594532eec4cc3` | AGPL-3.0 | C |",
        "| `grafana/loki` | `3.5.1` | `a74594532eec4cc3` | AGPL-3.0 | SA |",
    )


def case_inventory_row_missing(target: Path) -> None:
    mutate(
        target / "THIRD-PARTY.md",
        "| `github.com/go-chi/chi/v5` | `v5.4.0` | — | MIT | P | control-plane-go (direct) | "
        "https://pkg.go.dev/github.com/go-chi/chi/v5 |\n",
        "",
    )


def case_no_inventory(target: Path) -> None:
    (target / "THIRD-PARTY.md").unlink()


CASES = [
    ("baseline", lambda target: None, None),
    ("no_inventory", case_no_inventory, "отсутствует THIRD-PARTY.md"),
    ("product_license_mit", case_product_license, "LICENSE продукта не Apache-2.0"),
    ("module_version_drift", case_module_version_drift, "нет h1-хэша"),
    ("blocked_module", case_blocked_module, "запрещённый компонент поставки"),
    ("blocked_image", case_blocked_image, "запрещённый компонент поставки"),
    ("image_without_digest", case_image_without_digest, "нет пиннинга по @sha256:"),
    ("inventory_sa_class", case_inventory_sa_class, "класс SA запрещён"),
    ("inventory_row_missing", case_inventory_row_missing, "нет записи в THIRD-PARTY.md §1"),
]


def main() -> int:
    repo = find_repo_root()
    failures = 0
    for name, mutation, expected in CASES:
        with tempfile.TemporaryDirectory(prefix="b14-selftest-") as tmp:
            case_dir = Path(tmp) / "case"
            build_fixture(repo, case_dir)
            mutation(case_dir)
            rc, output = run_gate(case_dir)
        if expected is None:
            if rc == 0 and "B-14: PASS" in output:
                print(f"[ok]   {name}: PASS")
            else:
                failures += 1
                print(f"[fail] {name}: ожидался PASS, rc={rc}\n{output}")
        elif rc == 1 and expected in output:
            print(f"[ok]   {name}: красный гейт ({expected})")
        else:
            failures += 1
            print(f"[fail] {name}: ожидалась ошибка {expected!r}, rc={rc}\n{output}")
    total = len(CASES)
    print(f"B-14 selftest: {total - failures}/{total} кейсов прошли")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
