#!/usr/bin/env bash
# B-14 - Лицензии точных версий, NOTICE, модель поставки (офлайн-гейт).
#
# Проверяет: LICENSE продукта, инвентаризацию THIRD-PARTY.md (NOTICE/обязанности поставки),
# классификацию P/C/SA/NC для зависимостей из go.mod и образов из манифестов, пиннинг версий
# и digest, отсутствие SA/NC и GPL/AGPL-импортов.
#
# Контракт run-check.sh: exit 0 = EXECUTED_PASS, exit 2 = REQUIRED_PENDING, иначе EXECUTED_FAIL.
# Сеть, Docker и сборка не используются; проверка детерминирована и укладывается в лимит 10 runner minutes.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="${B14_REPO_ROOT:-$(pwd)}"

if ! command -v python3 >/dev/null 2>&1; then
  echo "B-14: python3 не найден, проверка невозможна" >&2
  exit 2
fi
if [[ ! -f "${here}/policy.json" ]]; then
  echo "B-14: отсутствует политика ${here}/policy.json" >&2
  exit 2
fi

python3 "${here}/b14.py" "${repo_root}"
