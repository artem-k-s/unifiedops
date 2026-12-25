#!/usr/bin/env python3
"""B-14 - license / NOTICE gate for the delivery set (offline, deterministic).

Не запускает сборку, сеть и сканеры: проверяет только репозиторий.

Контракт:
  exit 0 -> проверка пройдена (все компоненты поставки классифицированы, запрещённых нет);
  exit 1 -> есть проблемы (гейт красный);
  exit 2 -> проверка не может быть выполнена (нет обязательного файла политики).

Проверяет:
  1. LICENSE самого продукта - Apache-2.0;
  2. наличие инвентаризации `THIRD-PARTY.md` (NOTICE/third-party model): §1 зависимости, §2 образы,
     §3 обязанности поставки;
  3. каждую зависимость из go.mod: точная версия подтверждена `h1:`-хэшем в go.sum, лицензия
     зафиксирована в инвентаре, класс P, запрещённых (SA/NC, GPL/AGPL/BUSL/SSPL) нет;
  4. каждый образ из манифестов поставки: пиннинг по `@sha256:`, совпадение тега и префикса digest с
     инвентарём, класс P или C, для класса C - source offer (ссылка на исходники);
  5. запрещённые продукты (SA/NC) в путях модулей и в образах.
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

SEMVER = re.compile(r"^v\d")


class Report:
    def __init__(self) -> None:
        self.problems: list[str] = []
        self.warnings: list[str] = []
        self.checks: list[str] = []

    def ok(self, message: str) -> None:
        self.checks.append(message)

    def warn(self, message: str) -> None:
        self.warnings.append(message)

    def fail(self, message: str) -> None:
        self.problems.append(message)


def strip_ticks(value: str) -> str:
    return value.strip().strip("`").strip()


def read(path: Path) -> str:
    return path.read_text(encoding="utf-8", errors="replace")


def parse_markdown_tables(path: Path) -> tuple[dict[str, dict], dict[str, dict], list[str]]:
    """Возвращает (§1 по component, §2 по component, строки §3)."""
    text = read(path)
    sections: dict[str, list[str]] = {}
    current = None
    for line in text.splitlines():
        if line.startswith("## "):
            number = line[3:].strip().split(".")[0].strip()
            current = number
            sections.setdefault(current, [])
            continue
        if current is not None:
            sections[current].append(line)

    def rows(lines: list[str], column_count: int) -> dict[str, dict]:
        found: dict[str, dict] = {}
        for line in lines:
            stripped = line.strip()
            if not stripped.startswith("|") or not stripped.endswith("|"):
                continue
            fields = [cell.strip() for cell in stripped.strip("|").split("|")]
            if len(fields) != column_count:
                continue
            if set(fields[0]) <= set("-: ") or fields[0] == "Component":
                continue
            row = {
                "component": strip_ticks(fields[0]),
                "version": strip_ticks(fields[1]),
                "digest": strip_ticks(fields[2]),
                "license": fields[3],
                "class": strip_ticks(fields[4]),
                "scope": fields[5],
                "source": fields[6],
            }
            found[row["component"]] = row
        return found

    go_rows = rows(sections.get("1", []), 7)
    image_rows = rows(sections.get("2", []), 7)

    obligations: list[str] = []
    in_section = False
    for line in sections.get("3", []):
        if line.strip().startswith("## "):
            break
        if line.strip().startswith("- "):
            in_section = True
            obligations.append(line.strip())
        elif line.strip() and in_section:
            obligations[-1] += " " + line.strip()
    return go_rows, image_rows, obligations


def parse_go_mod(path: Path) -> list[tuple[str, str, bool]]:
    modules: list[tuple[str, str, bool]] = []
    in_require = False
    for raw in read(path).splitlines():
        line = raw.strip()
        if line.startswith("require ("):
            in_require = True
            continue
        if in_require and line == ")":
            in_require = False
            continue
        if in_require and line and not line.startswith("//"):
            parts = line.split()
            if len(parts) >= 2:
                modules.append((parts[0], parts[1], "// indirect" in line))
        elif line.startswith("require "):
            parts = line[len("require ") :].split()
            if len(parts) >= 2:
                modules.append((parts[0], parts[1], "// indirect" in line))
    return modules


def has_replace(path: Path) -> bool:
    return bool(re.search(r"^\s*(replace|exclude)\s+", read(path), re.M))


def blocked_by_prefix(name: str, prefixes: list[str]) -> str | None:
    for prefix in prefixes:
        if name == prefix or name.startswith(prefix + "/") or name.startswith(prefix + ":"):
            return prefix
    return None


def blocked_by_pattern(name: str, patterns: list[str]) -> str | None:
    lowered = name.lower()
    for pattern in patterns:
        if pattern.lower() in lowered:
            return pattern
    return None


def split_image_ref(ref: str) -> tuple[str, str | None, str | None]:
    name_and_tag, _, digest = ref.partition("@")
    digest = digest or None
    if ":" in name_and_tag:
        component, _, version = name_and_tag.rpartition(":")
        return component, version or None, digest
    return name_and_tag, None, digest


def collect_image_refs(root: Path, policy: dict) -> tuple[list[tuple[str, str, str | None]], list[str]]:
    refs: list[tuple[str, str, str | None]] = []
    skipped: list[str] = []
    seen: set[tuple[str, str, str | None]] = set()
    patterns = list(policy.get("images", {}).get("compose_globs", []))
    for pattern in patterns:
        for path in sorted(root.glob(pattern)):
            for line in read(path).splitlines():
                match = re.match(r"\s*image:\s*([^\s#]+)(?:\s+#.*)?$", line)
                if not match:
                    continue
                ref = match.group(1).strip("\"'")
                if "$" in ref:
                    skipped.append(f"{path.name}: {ref} (переменная в манифесте)")
                    continue
                component, version, digest = split_image_ref(ref)
                key = (component, version or "", digest)
                if key not in seen:
                    seen.add(key)
                    refs.append(key)
    for pattern in policy.get("images", {}).get("dockerfile_globs", []):
        for path in sorted(root.glob(pattern)):
            for raw in read(path).splitlines():
                match = re.match(r"\s*FROM\s+(\S+)", raw, re.I)
                if not match:
                    continue
                ref = match.group(1)
                if "@" not in ref and ":" not in ref:
                    continue  # внутренний build-stage alias, не образ
                component, version, digest = split_image_ref(ref)
                key = (component, version or "", digest)
                if key not in seen:
                    seen.add(key)
                    refs.append(key)
    return refs, skipped


def check_go_module(path: Path, repo: Path, go_rows: dict[str, dict], policy: dict, report: Report) -> int:
    go_policy = policy.get("go", {})
    allowed_licenses = set(go_policy.get("allowed_licenses", []))
    allowed_classes = set(go_policy.get("allowed_classes", ["P"]))
    blocked_licenses = go_policy.get("blocked_license_patterns", [])
    blocked_modules = go_policy.get("blocked_module_prefixes", [])
    module_name = path.parent.name
    modules = parse_go_mod(path)
    gosum_path = path.parent / "go.sum"
    if not gosum_path.is_file():
        report.fail(f"{module_name}: отсутствует go.sum (версии не подтверждены)")
        return 0
    sums = set()
    for line in read(gosum_path).splitlines():
        parts = line.split()
        if len(parts) >= 2:
            sums.add((parts[0], parts[1]))
    if go_policy.get("reject_replace_directives") and has_replace(path):
        report.fail(f"{module_name}: go.mod содержит replace/exclude - изменение версий не отслеживается")

    for name, version, _indirect in modules:
        label = f"{module_name}:{name}@{version}"
        if not SEMVER.match(version):
            report.fail(f"{label}: версия не зафиксирована (ожидается vX.Y.Z)")
        if (name, version) not in sums:
            report.fail(f"{label}: в go.sum нет h1-хэша - версия не подтверждена")
        if (name, version + "/go.mod") not in sums:
            report.fail(f"{label}: в go.sum нет хэша go.mod")
        blocked_module = blocked_by_prefix(name, blocked_modules)
        if blocked_module:
            report.fail(f"{label}: запрещённый компонент поставки ({blocked_module}, класс SA/NC или запрещённый импорт)")
        row = go_rows.get(name)
        if row is None:
            report.fail(f"{label}: нет записи в THIRD-PARTY.md §1 (лицензия не проверена)")
            continue
        if row["version"] != version:
            report.fail(f"{label}: в THIRD-PARTY.md §1 версия {row['version']} - инвентарь устарел")
            continue
        if row["class"] not in allowed_classes:
            report.fail(f"{label}: класс {row['class']} запрещён для Go-зависимостей (разрешено: {sorted(allowed_classes)})")
        license_name = row["license"]
        blocked_license = blocked_by_pattern(license_name, blocked_licenses)
        if blocked_license:
            report.fail(f"{label}: лицензия {license_name} запрещена ({blocked_license})")
        elif license_name not in allowed_licenses:
            report.fail(f"{label}: лицензия {license_name} не входит в разрешённый список")
    return len(modules)


def check_images(refs: list[tuple[str, str, str | None]], image_rows: dict[str, dict], policy: dict, report: Report) -> int:
    image_policy = policy.get("images", {})
    allowed_classes = set(image_policy.get("allowed_classes", ["P"]))
    source_offer_classes = set(image_policy.get("source_offer_classes", []))
    blocked_patterns = image_policy.get("blocked_component_patterns", [])
    require_digest = bool(image_policy.get("require_digest", True))

    for component, version, digest in refs:
        label = f"{component}:{version or 'latest'}"
        if blocked_pattern := blocked_by_pattern(component, blocked_patterns):
            report.fail(f"образ {label}: запрещённый компонент поставки ({blocked_pattern}, класс SA/NC)")
            continue
        if require_digest and not digest:
            report.fail(f"образ {label}: нет пиннинга по @sha256: (digest обязателен)")
        if not version:
            report.fail(f"образ {label}: не зафиксирован тег версии")
        row = image_rows.get(component)
        if row is None:
            report.fail(f"образ {label}: нет записи в THIRD-PARTY.md §2 (лицензия не проверена)")
            continue
        if row["version"] != (version or ""):
            report.fail(f"образ {label}: в THIRD-PARTY.md §2 версия {row['version']} - инвентарь устарел")
            continue
        expected_digest = row["digest"].split(":", 1)[-1]
        if digest and expected_digest and not digest.split(":", 1)[-1].startswith(expected_digest):
            report.fail(f"образ {label}: digest {digest[:26]}… не совпадает с инвентарём ({expected_digest})")
        if row["class"] not in allowed_classes:
            report.fail(f"образ {label}: класс {row['class']} запрещён (разрешено: {sorted(allowed_classes)})")
        if row["class"] in source_offer_classes and not row["source"].lower().startswith("http"):
            report.fail(f"образ {label}: для класса {row['class']} нужен source offer (ссылка на исходники)")
    return len(refs)


def main(argv: list[str]) -> int:
    root = Path(argv[0]) if argv else Path.cwd()
    here = Path(__file__).resolve().parent
    policy_path = here / "policy.json"
    if not policy_path.is_file():
        print(f"B-14: отсутствует политика {policy_path}", file=sys.stderr)
        return 2
    policy = json.loads(read(policy_path))
    report = Report()

    license_path = root / policy.get("license_file", "LICENSE")
    if not license_path.is_file():
        report.fail("отсутствует LICENSE продукта")
    else:
        text = read(license_path)
        if "Apache License" not in text or "Version 2.0" not in text:
            report.fail(f"LICENSE продукта не Apache-2.0 (ожидается текст Apache License 2.0)")
        else:
            report.ok("LICENSE продукта: Apache-2.0")

    inventory_path = root / policy.get("inventory_file", "THIRD-PARTY.md")
    go_rows: dict[str, dict] = {}
    image_rows: dict[str, dict] = {}
    obligations: list[str] = []
    if not inventory_path.is_file():
        report.fail(f"отсутствует {policy.get('inventory_file')} - NOTICE/third-party инвентаризация не подтверждена")
    else:
        go_rows, image_rows, obligations = parse_markdown_tables(inventory_path)
        if not go_rows:
            report.fail("в THIRD-PARTY.md §1 нет таблицы Go-зависимостей")
        if not image_rows:
            report.fail("в THIRD-PARTY.md §2 нет таблицы образов")
        if len(obligations) < 3:
            report.fail("в THIRD-PARTY.md §3 не описаны обязанности поставки (нужно >= 3 пунктов)")
        else:
            report.ok(
                f"THIRD-PARTY.md: {len(go_rows)} Go-зависимостей, {len(image_rows)} образов, "
                f"{len(obligations)} пунктов обязанностей"
            )

    module_count = 0
    go_mod_files = []
    for pattern in policy.get("go", {}).get("module_globs", ["*/go.mod"]):
        go_mod_files.extend(sorted(root.glob(pattern)))
    go_mod_files = sorted({path for path in go_mod_files if path.is_file()})
    if not go_mod_files:
        report.fail("не найден ни один go.mod - проверять нечего (fail-closed)")
    for path in go_mod_files:
        module_count += check_go_module(path, root, go_rows, policy, report)
    if go_mod_files:
        report.ok(f"Go-зависимости: {len(go_mod_files)} модуля, {module_count} записей go.mod проверено")

    refs, skipped = collect_image_refs(root, policy)
    for item in skipped:
        report.warn(f"образ пропущен при разборе манифеста: {item}")
    if not refs:
        report.fail("в манифестах поставки не найдено образов - проверять нечего (fail-closed)")
    image_count = check_images(refs, image_rows, policy, report)
    if refs:
        report.ok(f"Образы поставки: {image_count} ссылок проверено (тег + digest + класс)")

    used_modules = {name for path in go_mod_files for name, _v, _i in parse_go_mod(path)}
    for name in sorted(set(go_rows) - used_modules):
        report.warn(f"инвентарь содержит неиспользуемую зависимость: {name}")

    for line in report.checks:
        print(f"[ok]   {line}")
    for line in report.warnings:
        print(f"[warn] {line}")
    for line in report.problems:
        print(f"[fail] {line}")
    if report.problems:
        print(f"B-14: FAIL - {len(report.problems)} проблем лицензионного гейта")
        return 1
    print("B-14: PASS - компоненты поставки классифицированы, запрещённых классов нет")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
