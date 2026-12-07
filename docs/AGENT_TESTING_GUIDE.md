# Проверка агента UnifiedOps

1. Установите Control Plane и выпустите клиентский сертификат и ключ организации по [быстрому старту](../QUICKSTART.md).
2. Запустите агент из [быстрого старта](../QUICKSTART.md#4-подключите-агента-и-проверьте-каталог). Для повторных проверок подойдут `bash infra-agent-go/test-agent-linux.sh HOST:9444` или `.\infra-agent-go\test-agent-windows.ps1 -Endpoint HOST:9444` с адресом вашего Control Plane. При необходимости задайте `UNIFIEDOPS_PKI_DIR`. Ключ берётся из `AGENT_API_KEY` или запрашивается при запуске.
3. Одобрите новый агент и перезапустите его для быстрой проверки снимка. Откройте **Agents → Inventory** и каталог **Assets**.

[Настройки агента](agent/configuration.md) · [План тестирования](development/TEST_PLAN.md)
