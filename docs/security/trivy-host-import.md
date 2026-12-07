# Импорт отчёта Trivy о пакетах хоста

Выберите хост с актуальным снимком пакетов в каталоге **Assets**. Запустите Trivy в режиме rootfs для его операционной системы и сохраните список пакетов вместе с находками.

```bash
trivy rootfs --scanners vuln --list-all-pkgs --format json \
  --output trivy-host.json /
```

Импортируйте JSON командой `PUT /api/v1/agents/{agentId}/assets/{assetId}/scans/trivy/rootfs`. Используйте UUID агента и актива `host`. Запись доступна администратору tenant или оператору с активной ролью `org_user` или `org_admin` в организации агента.

Control Plane сверяет полный набор имён, установленных версий и архитектур из отчёта с актуальным снимком одного менеджера пакетов. Данные разных менеджеров сверяются отдельно. Alpine использует APK, Debian и Ubuntu — dpkg. Для указанных в контракте семейств RPM учитываются epoch и release. Проверены реальные наборы Alpine и Debian. Отчёт без списка пакетов возвращает `400`. Несовпадающий набор или отсутствие раздела пакетов в последнем снимке возвращает `422`.

Для отчёта больше 16 МиБ оставьте поля, необходимые для сверки и чтения находок.

```bash
jq -c '{
  SchemaVersion, ArtifactType, CreatedAt, Metadata:{OS:.Metadata.OS},
  Results:[.Results[] | select(.Class=="os-pkgs") | {
    Class, Type, Packages:[.Packages[] | {Name,Epoch,Version,Release,Arch}],
    Vulnerabilities:[(.Vulnerabilities // [])[] |
      {VulnerabilityID,PkgName,InstalledVersion,FixedVersion,Severity}]
  }]
}' trivy-host.json > trivy-host-packages.json
```

В БД сохраняются нормализованные находки, отпечаток набора пакетов, время снимка, время сканирования при наличии и время импорта. Повторный импорт заменяет отчёт хоста и фиксируется в аудите. В карточке хоста кнопка **View Host Findings** открывает поиск по пакету и идентификатору уязвимости. Если состав пакетов изменился или агент пропустил их сбор, страница показывает, что отчёт относится к более раннему снимку.

Актуальные находки хоста с указанной исправленной версией входят в **View Reported Fixes**. [Планирование исправлений](trivy-image-import.md#планирование-исправлений)

Для существующей БД примените миграцию `024` перед обновлением Control Plane. [REST API](../api/control-plane-rest-api.md#отчёты-trivy) · [Миграция 024](../../go-deployment/configs/migrations/024_trivy_host_scans.sql)
