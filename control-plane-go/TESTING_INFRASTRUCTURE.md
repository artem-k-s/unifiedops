# Testing Infrastructure Setup

## Отдельная тестовая БД

Для изоляции тестов от production данных используется отдельная БД.

### Запуск тестовой БД

```bash
# Запустить только тестовую БД
cd go-deployment
docker-compose --profile test up -d postgres-test

# Проверить статус
docker-compose ps postgres-test

# Посмотреть логи
docker-compose logs -f postgres-test
```

### Остановка тестовой БД

```bash
cd go-deployment
docker-compose --profile test down postgres-test
```

### Конфигурация

- **Production БД:** `localhost:5433/aidevops`
- **Test БД:** `localhost:5434/aidevops_test`

### Запуск тестов

```bash
# Убедитесь, что тестовая БД запущена
cd go-deployment
docker-compose --profile test up -d postgres-test

# Запустите тесты
cd ../control-plane-go
make test-integration
```

### Очистка тестовых данных

Тесты автоматически очищают данные после выполнения в методе `Cleanup()`.

### Важно!

⚠️ **Тесты больше НЕ трогают production БД!**
- Production: `localhost:5433/aidevops` ✅ Защищена
- Test: `localhost:5434/aidevops_test` ✅ Изолирована
