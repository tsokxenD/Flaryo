# Сборка Windows x64

Содержимое этой папки — самостоятельный Go-модуль. В него **не включены** профили, секреты, готовый транспорт и системный WebView2 Runtime. Установщик выпуска содержит проверенные компоненты. Собственные права на код Flaryo не следует выводить из сторонних файлов лицензий.

Требуются Go 1.25 или совместимая более новая версия, Python 3.10+, NSIS 3 (с Unicode), 7-Zip и WebView2 для работы Windows-приложения. Зависимости Go зафиксированы в `go.mod/go.sum`. Команды ниже выполняются в папке `windows` из PowerShell:

```powershell
go mod download
go test ./...
go vet ./...
# Скачайте официальный архив 16.0.4, проверьте подпись/хеш у Tor Project.
python scripts/stage_runtime.py C:\downloads\tor-expert-bundle-windows-x86_64-16.0.4.tar.gz
$env:GOOS="windows"
$env:GOARCH="amd64"
$env:CGO_ENABLED="0"
go build -trimpath -buildvcs=false -ldflags "-s -w -H=windowsgui" -o payload/Emberlane.exe .
$env:MAKENSIS=(Get-Command makensis).Source
$env:SEVENZIP=(Get-Command 7z).Source
python packaging/package.py
```

[Официальный Tor Expert Bundle и подпись](https://archive.torproject.org/tor-package-archive/torbrowser/16.0.4/) · [SHA-256 от Tor Project](https://archive.torproject.org/tor-package-archive/torbrowser/16.0.4/sha256sums-signed-build.txt). Скрипт сверяет весь архив и каждый используемый файл, копирует только разрешённый набор и не запускает содержимое архива. Требуется исходный файл с точным хешем, а не произвольный архив `tor.exe`. Перед повторной сборкой используйте отдельный чистый каталог payload.

Пакет появится в `release/Flaryo-1.0.1a-Windows-Setup.zip`. Перед упаковкой используются оригинальные ICO и ресурс Go/PE; чтобы заменить значок, обновите `assets` и пересоберите `icon_windows_amd64.syso` командой `python scripts/build_pe_resources.py` (также обновляет свойства версии и название Flaryo). Производится кросс-сборка Windows x64, затем installer извлекается повторно, и его содержимое сверяется с первоначальными файлами.

Для полного интеграционного прогона GO-тестов используются дополнительные локальные Chromium и транспортные двоичные файлы. Конкретную систему, сеть, DPI, устройства и доступность мостов нужно проверять отдельно. Ссылка для проверки обновлений официальной сборки задана в `public_updates.go`: в форке замените её на собственный релизный репозиторий или оставьте пустой, чтобы отключить проверку.

Окно установки, современный выбор папок Проводника, подготовка отдельного EXE предпросмотра и сценарии проверки на Windows описаны в [packaging/ui/README.md](packaging/ui/README.md).
