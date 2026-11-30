# BuildKit для Docker-превью

BuildKit 0.35.0 использует контекст входящего HTTP-запроса для проверки политики.
BusyBox wget закрывает запись в TCP-соединение сразу после отправки HTTPS-запроса
прокси. Go отменяет этот контекст, и сборщик возвращает 403 для разрешённого адреса.
Патч использует контекст шага сборки и ограничивает проверку 30 секундами.

Сборка локального образа из корня репозитория:

```powershell
docker build -t oncrew-buildkit:0.35.0-1 backend/internal/dockerpreview/buildkit
```

Проверка с Buildx 0.37.2 и существующей политикой:

```powershell
$source = 'backend/internal/dockerpreview'
$testDir = Join-Path $env:TEMP ('oncrew-buildkit-test-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $testDir | Out-Null
Copy-Item "$source/buildkit/test/Dockerfile" $testDir
Copy-Item "$source/policy/*.rego" $testDir

docker buildx create --name oncrew-buildkit-test --driver docker-container --driver-opt image=oncrew-buildkit:0.35.0-1 --buildkitd-flags '--proxy-network --oci-worker-net=bridge' --bootstrap
docker buildx inspect oncrew-buildkit-test

Push-Location $testDir
try {
    docker buildx policy test .
    docker buildx build --builder oncrew-buildkit-test --no-cache --progress=plain --policy 'strict=true,log-level=info' .
} finally {
    Pop-Location
    docker buildx rm oncrew-buildkit-test
}
```

В `inspect` ожидаются версия `v0.35.0-oncrew.1` и сеть воркера `cni`. Сборка
должна завершиться успешно: запрос к npm получает `ALLOW`, а запрос к
`example.com` получает `DENY` и HTTP 403.
