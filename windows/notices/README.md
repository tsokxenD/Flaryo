# Сведения о сторонних компонентах

Сторонние лицензии действуют для указанных компонентов, не являются общей лицензией Emberlane и не означают одобрения проекта их авторами. Эта программа не является официальным продуктом Tor Project или Microsoft.

| Компонент | Происхождение и уведомления |
|---|---|
| Tor, lyrebird, WebTunnel, компоненты сборки | В Windows используется неизменённый набор из [официального Tor Expert Bundle 16.0.4](https://archive.torproject.org/tor-package-archive/torbrowser/16.0.4/). Tor 0.4.9.18; lyrebird 0.10.0 с WebTunnel 0.0.7. Полные составные уведомления в [tor/](tor/), в том числе лицензии и NOTICE зависимостей. [Исходники Tor](https://gitlab.torproject.org/tpo/core/tor), [lyrebird](https://gitlab.torproject.org/tpo/anti-censorship/pluggable-transports/lyrebird), [сборка пакетов](https://gitlab.torproject.org/tpo/applications/tor-browser-build). |
| Геоданные выходов Tor | База [IPFire Location](https://location.ipfire.org/), CC BY-SA 4.0; преобразована Tor Project в geoip/geoip6. Поставляется без изменений; заголовки и сведения о происхождении сохранены. [Условия](https://creativecommons.org/licenses/by-sa/4.0/). |
| Карта интерфейса | [Natural Earth](https://www.naturalearthdata.com/about/terms-of-use/), public domain. Контуры 1:110m и 1:50m упрощены и перепроецированы локально. Это декоративная карта, не источник точного местоположения сети. |
| Inter 4.001 | [Inter Project](https://github.com/rsms/inter), SIL OFL 1.1; метаданные шрифта: © 2016 The Inter Project Authors; также см. [поставляемый текст OFL](Inter-OFL.txt). |
| Go и x/sys | [Go](https://go.dev), BSD; [Go-LICENSE](Go-LICENSE.txt) и [Go-xsys-LICENSE](Go-xsys-LICENSE.txt). |
| Go WebView2 bindings, go-winloader | [go-webview2](https://github.com/jchv/go-webview2), MIT; [go-winloader](https://github.com/jchv/go-winloader), см. [WinLoader notice](WinLoader-LICENSE.txt) и [bindings notice](WebView2-bindings-LICENSE.txt). |
| Microsoft WebView2Loader | Встроенный SDK loader 1.0.992.28, [условия Microsoft](WebView2Loader-LICENSE.txt), BSD-3-Clause. Сам WebView2 Runtime не входит в установщик. |
| NSIS 3 | [NSIS](https://nsis.sourceforge.io/License). Для публичного установщика выбран zlib. [Лицензии и уведомления используемой дистрибуции](NSIS-notices.txt). |

Xray-core не входит в установщик этого выпуска. Совместимость чтения старых настроек не означает, что новый интерфейс предлагает платные профили или подписки.
