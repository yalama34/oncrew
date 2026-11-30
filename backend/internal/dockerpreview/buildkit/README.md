# BuildKit для Docker-превью

BuildKit 0.35.0 использует контекст входящего HTTP-запроса для проверки политики.
BusyBox wget закрывает запись в TCP-соединение сразу после отправки HTTPS-запроса
прокси. Go отменяет этот контекст, и сборщик возвращает 403 для разрешённого адреса.
Патч использует контекст шага сборки и ограничивает проверку 30 секундами.
Для Node сборщик подключает системное хранилище сертификатов с временным CA
прокси через `NODE_EXTRA_CA_CERTS`. Эта переменная добавляется к процессу
сборки, проверка TLS остаётся включённой.

Сборка локального образа из корня репозитория:

```powershell
docker build -t oncrew-buildkit:0.35.0-1 backend/internal/dockerpreview/buildkit
```

Проверка с Buildx 0.39.0 из запущенного профиля `docker-preview`:

```powershell
$source = 'backend/internal/dockerpreview'
docker compose exec -T docker-preview mkdir -p /tmp/policy-test
Get-Content -Raw "$source/buildkit/test/Dockerfile" | docker compose exec -T docker-preview sh -c 'cat > /tmp/policy-test/Dockerfile'
Get-Content -Raw "$source/policy/Dockerfile.rego" | docker compose exec -T docker-preview sh -c 'cat > /tmp/policy-test/Dockerfile.rego'
Get-Content -Raw "$source/policy/Dockerfile_test.rego" | docker compose exec -T docker-preview sh -c 'cat > /tmp/policy-test/Dockerfile_test.rego'
docker compose exec -T docker-preview docker buildx inspect oncrew-app
docker compose exec -T -w /tmp/policy-test docker-preview docker buildx policy test .
docker compose exec -T docker-preview docker buildx build --builder oncrew-app --no-cache --progress=plain --policy 'strict=true,log-level=info' /tmp/policy-test
docker compose exec -T docker-preview docker buildx build --builder oncrew-app --no-cache --progress=plain --policy 'strict=true,log-level=info' --target npm-test /tmp/policy-test
```

В `inspect` ожидаются версия `v0.35.0-oncrew.1` и сеть воркера `cni`. Сборка
должна завершиться успешно: запрос к npm получает `ALLOW`, а запрос к
`example.com` получает `DENY` и HTTP 403.
