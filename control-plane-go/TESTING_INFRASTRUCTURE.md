# Тестовая инфраструктура UnifiedOps Control Plane

Для изолированных тестов задайте пароль в корневом `.env` и выполните `make test-db-up` из корня репозитория. Сервис `postgres-test` использует свой том и БД `aidevops_test` на локальном порту 5434. `make test-db-status` проверяет состояние, `make test-db-down` останавливает контейнер. Для удалённой или отдельной изолированной тестовой БД используйте `TEST_DATABASE_URL`.

[Полный план тестирования](../docs/development/TEST_PLAN.md) · [Инструкции для Windows](../docs/development/TESTING_WINDOWS_JS.md)
