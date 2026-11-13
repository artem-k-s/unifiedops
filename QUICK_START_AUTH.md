# 🚀 Quick Start: Authentication Setup

## Шаг 1: Применить миграцию БД
```powershell
cd d:/project/ai-devops/go-deployment
Get-Content configs/init-db.sql | docker exec -i aidevops-postgres-go psql -U aidevops -d aidevops
```

## Шаг 2: Пересобрать Control Plane
```powershell
cd d:/project/ai-devops/control-plane-go
docker build -t ai-devops/control-plane:latest .
```

## Шаг 3: Запустить Control Plane
```powershell
cd d:/project/ai-devops/go-deployment
docker-compose up -d control-plane
```

## Шаг 4: Проверить логи
```powershell
docker logs -f aidevops-control-plane-go
```

## Шаг 5: Открыть в браузере
```
https://localhost:8443
```

**Credentials:**
- Username: `admin`
- Password: `admin123`

---

## Troubleshooting

### Ошибка компиляции
```powershell
# Обновить go.mod
cd d:/project/ai-devops/control-plane-go
go mod tidy
```

### БД не обновилась
```powershell
# Войти в PostgreSQL
docker exec -it aidevops-postgres-go psql -U aidevops -d aidevops

# Проверить таблицу sessions
\d sessions

# Проверить пользователя
SELECT username, role FROM users WHERE username = 'admin';
```

### Control Plane не запускается
```powershell
# Посмотреть логи
docker logs aidevops-control-plane-go

# Пересоздать контейнер
docker-compose stop control-plane
docker-compose rm -f control-plane
docker-compose up -d control-plane
```
