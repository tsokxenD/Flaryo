ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Emberlane.exe"
IfErrors fl_install_fail
!insertmacro ReportProgress 10
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Emberlane.ico"
IfErrors fl_install_fail
!insertmacro ReportProgress 10
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Flaryo-Updater.exe"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Go-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Go-xsys-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/WebView2-bindings-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/WinLoader-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/Go-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/Go-xsys-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/Inter-OFL.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/NSIS-notices.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/Natural-Earth.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/README.md"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/WebView2-bindings-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/WebView2Loader-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices"
File "${PAYLOAD}/notices/WinLoader-LICENSE.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices\tor"
File "${PAYLOAD}/notices/tor/conjure.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices\tor"
File "${PAYLOAD}/notices/tor/libevent.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 13
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices\tor"
File "${PAYLOAD}/notices/tor/lyrebird.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 14
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices\tor"
File "${PAYLOAD}/notices/tor/openssl.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 14
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices\tor"
File "${PAYLOAD}/notices/tor/tor.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 14
ClearErrors
SetOutPath "$PLUGINSDIR\files\notices\tor"
File "${PAYLOAD}/notices/tor/zlib.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 14
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime"
File "${PAYLOAD}/tor-runtime/Expert-Bundle-16.0.4.original-package.asc"
IfErrors fl_install_fail
!insertmacro ReportProgress 14
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime"
File "${PAYLOAD}/tor-runtime/Expert-Bundle-16.0.4.original-package.sha256"
IfErrors fl_install_fail
!insertmacro ReportProgress 14
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\data"
File "${PAYLOAD}/tor-runtime/data/geoip"
IfErrors fl_install_fail
!insertmacro ReportProgress 23
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\data"
File "${PAYLOAD}/tor-runtime/data/geoip6"
IfErrors fl_install_fail
!insertmacro ReportProgress 38
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\data"
File "${PAYLOAD}/tor-runtime/data/torrc-defaults"
IfErrors fl_install_fail
!insertmacro ReportProgress 38
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\docs"
File "${PAYLOAD}/tor-runtime/docs/conjure.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 38
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\docs"
File "${PAYLOAD}/tor-runtime/docs/libevent.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 38
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\docs"
File "${PAYLOAD}/tor-runtime/docs/lyrebird.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 39
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\docs"
File "${PAYLOAD}/tor-runtime/docs/openssl.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 39
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\docs"
File "${PAYLOAD}/tor-runtime/docs/tor.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 39
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\docs"
File "${PAYLOAD}/tor-runtime/docs/zlib.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 39
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\tor\pluggable_transports"
File "${PAYLOAD}/tor-runtime/tor/pluggable_transports/lyrebird.exe"
IfErrors fl_install_fail
!insertmacro ReportProgress 56
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\tor\pluggable_transports"
File "${PAYLOAD}/tor-runtime/tor/pluggable_transports/pt_config.json"
IfErrors fl_install_fail
!insertmacro ReportProgress 56
ClearErrors
SetOutPath "$PLUGINSDIR\files\tor-runtime\tor"
File "${PAYLOAD}/tor-runtime/tor/tor.exe"
IfErrors fl_install_fail
!insertmacro ReportProgress 65
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Начало.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 65
ClearErrors
SetOutPath "$PLUGINSDIR\files"
File "${PAYLOAD}/Проверка.txt"
IfErrors fl_install_fail
!insertmacro ReportProgress 66
