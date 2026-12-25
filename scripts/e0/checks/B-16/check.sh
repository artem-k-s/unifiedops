#!/usr/bin/env bash
# B-16 - Потребление ресурсов профилей Minimal и Standard.
#
# Статус: REQUIRED_PENDING (exit 2) - бюджеты профилей не утверждены, полного стека нет.
#
# Что сделано и доказуемо: частичное измерение `measure.py` поднимает официальные контейнеры
# тех же версий, что используют проверки потоков A/B (Zabbix 7.0 + MariaDB, GLPI 10.0.28 +
# MariaDB, NetBox v4.7.8 + PostgreSQL/Redis, Keycloak 26.8.4 dev), ждёт готовности и снимает
# фактические cgroup-метрики (memory.current, memory.peak, delta cpu usage). Результат пишется
# в `e0-evidence/B-16-measurement.md` и machine-readable строкой `B-16-MEASUREMENT-JSON:`.
# Это входные данные для бюджетов, а НЕ подтверждение профилей: профили включают MeshCentral,
# GLPI, Zabbix-агентов, ядро UnifiedOps и нагрузку, которых на одном runner нет.
#
# Почему статус остаётся REQUIRED_PENDING:
#   * утверждённых владельцем бюджетов RAM/CPU для Minimal/Standard нет
#     (значения docs/architecture/INSTALL_PROFILES.md помечены PROPOSED (E0));
#   * нет полного стека профиля и устойчивого окна нагрузки - одно измерение идле не является
#     измерением профиля;
#   * сетевые/дисковые метрики и деградация под нагрузкой не измеряются.
#
# Что нужно, чтобы включить проверку: утверждённые бюджеты + стенд профиля со сбором метрик
# (Prometheus/otel-collector есть в go-deployment) и протокол окна нагрузки с привязкой к digest образа.
# До этого статус остаётся REQUIRED_PENDING; измерение не подменяется оценкой из документа.
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="${B16_REPO_ROOT:-$(pwd)}"

if ! command -v python3 >/dev/null 2>&1; then
  echo "B-16: python3 не найден, измерение невозможно (REQUIRED_PENDING)" >&2
  exit 2
fi

cd "${repo_root}" || {
  echo "B-16: не удалось войти в ${repo_root} (REQUIRED_PENDING)" >&2
  exit 2
}

# measure.py всегда завершается кодом 2 (REQUIRED_PENDING): измерение — входные данные, не PASS.
python3 "${here}/measure.py"
rc=$?
if [ "${rc}" -ne 2 ]; then
  echo "B-16: measure.py вернул ${rc}; статус всё равно REQUIRED_PENDING (бюджеты не утверждены)" >&2
fi
exit 2
