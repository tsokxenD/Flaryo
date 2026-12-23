Unicode true
RequestExecutionLevel user
SetCompressor /SOLID zlib
BrandingText "Emberlane · Установка для текущего пользователя"
Name "Emberlane"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Emberlane"
VIProductVersion "1.0.0.0"
VIAddVersionKey /LANG=1049 "ProductName" "Emberlane"
VIAddVersionKey /LANG=1049 "FileVersion" "1.0.0"
VIAddVersionKey /LANG=1049 "LegalCopyright" "Emberlane; лицензии компонентов входят в комплект."
VIAddVersionKey /LANG=1049 "FileDescription" "Установщик Emberlane для Windows x64"
VIAddVersionKey /LANG=1049 "OriginalFilename" "Emberlane-Setup.exe"

!include MUI2.nsh
!include x64.nsh
!define UNINSTALLKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Emberlane.Desktop"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define RUNNAME "Emberlane.Desktop"
!define OWNER "Emberlane.UserInstall.1"
!define MUI_ICON "${PAYLOAD}\Emberlane.ico"
!define MUI_UNICON "${PAYLOAD}\Emberlane.ico"
!define MUI_WELCOMEPAGE_TEXT "Emberlane будет установлен только для твоего профиля Windows. Права администратора не нужны. Для окна нужна среда Microsoft Edge WebView2.$\r$\n$\r$\nУстановщик добавит программу в меню «Пуск» и создаст ярлык на рабочем столе. Системный прокси и автозапуск не меняются."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Emberlane.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Открыть Emberlane"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Var DesktopLink
Var StartLink
Var CheckLink
Var Reference

Function .onInit
  SetShellVarContext current
  StrCpy $INSTDIR "$LOCALAPPDATA\Programs\Emberlane"
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP|MB_OK "Требуется Windows 10/11 x64." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  SetRegView 64
  FindWindow $0 "EmberlaneNotifyWindow" "Emberlane"
  ${If} $0 <> 0
    MessageBox MB_ICONEXCLAMATION|MB_OK "Закрой Emberlane через его меню возле часов: «Выйти». Затем снова запусти установщик." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  IfFileExists "$INSTDIR\*.*" 0 init_ok
  ReadRegStr $1 HKCU "${UNINSTALLKEY}" "InstallLocation"
  StrCmp $1 "$INSTDIR" 0 init_refuse
  ClearErrors
  FileOpen $2 "$INSTDIR\Emberlane.Installation" r
  IfErrors init_refuse
  FileRead $2 $3
  FileClose $2
  StrCmp $3 "${OWNER}" init_ok init_refuse
init_refuse:
  MessageBox MB_ICONSTOP|MB_OK "Папка $INSTDIR уже занята другой установкой. Файлы не были изменены." /SD IDOK
  SetErrorLevel 1
  Abort
init_ok:
FunctionEnd

Section "Emberlane" install
  SetShellVarContext current
  SetRegView 64
  SetOverwrite on
  !include "payload-install.nsh"
  SetOutPath "$INSTDIR"
  StrCpy $9 '"$INSTDIR\Emberlane.exe" "%1"'
  ReadRegStr $8 HKCU "Software\Classes\emberlane\shell\open\command" ""
  ${If} $8 == ""
  ${OrIf} $8 == $9
    WriteRegStr HKCU "Software\Classes\emberlane" "" "URL:Emberlane Import"
    WriteRegStr HKCU "Software\Classes\emberlane" "URL Protocol" ""
    WriteRegStr HKCU "Software\Classes\emberlane\shell\open\command" "" '$9'
  ${EndIf}

  WriteUninstaller "$INSTDIR\Uninstall.exe"
  FileOpen $0 "$INSTDIR\Emberlane.Installation" w
  FileWrite $0 "${OWNER}"
  FileClose $0
  WriteRegStr HKCU "${UNINSTALLKEY}" "DisplayName" "Emberlane"
  WriteRegStr HKCU "${UNINSTALLKEY}" "DisplayVersion" "1.0.0"
  WriteRegStr HKCU "${UNINSTALLKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALLKEY}" "DisplayIcon" "$INSTDIR\Emberlane.ico"
  WriteRegStr HKCU "${UNINSTALLKEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${UNINSTALLKEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegDWORD HKCU "${UNINSTALLKEY}" "EstimatedSize" 46500
  WriteRegDWORD HKCU "${UNINSTALLKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALLKEY}" "NoRepair" 1

  ; Exact copied reference, used to avoid deleting a replaced personal shortcut.
  CreateDirectory "$INSTDIR\shortcut-check"
  IfFileExists "$INSTDIR\shortcut-check\Emberlane.lnk" linkref_ready 0
  CreateShortCut "$INSTDIR\shortcut-check\Emberlane.lnk" "$INSTDIR\Emberlane.exe" "" "$INSTDIR\Emberlane.ico" 0 SW_SHOWNORMAL "" "Emberlane"
linkref_ready:
  ReadRegStr $DesktopLink HKCU "${UNINSTALLKEY}" "DesktopLink"
  StrCmp $DesktopLink "Emberlane" links_start 0
  StrCmp $DesktopLink "Emberlane (приложение)" links_start 0
  StrCpy $DesktopLink "Emberlane"
  IfFileExists "$DESKTOP\$DesktopLink.lnk" 0 desk_create
  StrCpy $DesktopLink "Emberlane (приложение)"
  IfFileExists "$DESKTOP\$DesktopLink.lnk" links_start 0
desk_create:
  StrCmp $DesktopLink "Emberlane" desk_copy 0
  IfFileExists "$INSTDIR\shortcut-check\Emberlane (приложение).lnk" desk_copy 0
  CreateShortCut "$INSTDIR\shortcut-check\Emberlane (приложение).lnk" "$INSTDIR\Emberlane.exe" "" "$INSTDIR\Emberlane.ico" 0 SW_SHOWNORMAL "" "Emberlane"
desk_copy:
  ClearErrors
  CopyFiles /SILENT /FILESONLY "$INSTDIR\shortcut-check\$DesktopLink.lnk" "$DESKTOP"
  IfErrors links_start
  WriteRegStr HKCU "${UNINSTALLKEY}" "DesktopLink" "$DesktopLink"

links_start:
  CreateDirectory "$SMPROGRAMS\Emberlane"
  ReadRegStr $StartLink HKCU "${UNINSTALLKEY}" "StartLink"
  StrCmp $StartLink "1" done 0
  IfFileExists "$SMPROGRAMS\Emberlane\Emberlane.lnk" done 0
  ClearErrors
  CopyFiles /SILENT /FILESONLY "$INSTDIR\shortcut-check\Emberlane.lnk" "$SMPROGRAMS\Emberlane"
  IfErrors done
  WriteRegStr HKCU "${UNINSTALLKEY}" "StartLink" "1"
done:
SectionEnd

Function un.onInit
  SetShellVarContext current
  SetRegView 64
  StrCpy $INSTDIR "$LOCALAPPDATA\Programs\Emberlane"
  ReadRegStr $0 HKCU "${UNINSTALLKEY}" "InstallLocation"
  StrCmp $0 "$INSTDIR" 0 not_owned
  ClearErrors
  FileOpen $1 "$INSTDIR\Emberlane.Installation" r
  IfErrors not_owned
  FileRead $1 $2
  FileClose $1
  StrCmp $2 "${OWNER}" 0 not_owned
  FindWindow $0 "EmberlaneNotifyWindow" "Emberlane"
  StrCmp $0 "0" un_ready
  MessageBox MB_ICONEXCLAMATION|MB_OK "Закрой Emberlane через меню возле часов: «Выйти». Затем повтори удаление." /SD IDOK
  SetErrorLevel 1
  Abort
not_owned:
  MessageBox MB_ICONSTOP|MB_OK "Установленная копия этого профиля не найдена. Ничего не было удалено." /SD IDOK
  SetErrorLevel 1
  Abort
un_ready:
FunctionEnd

Function un.IsSameLink
  StrCpy $R9 "0"
  ClearErrors
  FileOpen $0 "$CheckLink" r
  IfErrors compare_done
  ClearErrors
  FileOpen $1 "$Reference" r
  IfErrors compare_close_first
  FileSeek $0 0 END $2
  FileSeek $1 0 END $3
  StrCmp $2 $3 0 compare_close
  IntCmpU $2 0 compare_close compare_close 0
  IntCmpU $2 65536 compare_close 0 compare_close
  FileSeek $0 0 SET
  FileSeek $1 0 SET
compare_loop:
  ClearErrors
  FileReadByte $0 $2
  IfErrors compare_eof
  ClearErrors
  FileReadByte $1 $3
  IfErrors compare_close
  StrCmp $2 $3 compare_loop compare_close
compare_eof:
  ClearErrors
  FileReadByte $1 $3
  IfErrors compare_same compare_close
compare_same:
  StrCpy $R9 "1"
compare_close:
  FileClose $1
compare_close_first:
  FileClose $0
compare_done:
FunctionEnd

Section "Uninstall"
  SetRegView 64
  ReadRegStr $8 HKCU "Software\Classes\emberlane\shell\open\command" ""
  StrCpy $9 '"$INSTDIR\Emberlane.exe" "%1"'
  ${If} $8 == $9
    DeleteRegKey HKCU "Software\Classes\emberlane"
  ${EndIf}
  SetShellVarContext current
  SetRegView 64

  IfFileExists "$LOCALAPPDATA\Emberlane\proxy-restore-v1.json" 0 proxy_restored
  ExecWait '"$INSTDIR\Emberlane.exe" --restore-proxy' $R1
  StrCmp $R1 "0" proxy_restored
  MessageBox MB_ICONSTOP|MB_OK "Не удалось восстановить настройки прокси Windows. Файлы программы не были удалены." /SD IDOK
  SetErrorLevel 1
  Abort
proxy_restored:
  ReadRegStr $0 HKCU "${RUNKEY}" "${RUNNAME}"
  StrCmp $0 '$\"$INSTDIR\Emberlane.exe$\"' 0 run_keep
  DeleteRegValue HKCU "${RUNKEY}" "${RUNNAME}"
run_keep:
  ReadRegStr $DesktopLink HKCU "${UNINSTALLKEY}" "DesktopLink"
  StrCmp $DesktopLink "Emberlane" desktop_primary desktop_alt
desktop_primary:
  StrCpy $Reference "$INSTDIR\shortcut-check\Emberlane.lnk"
  Goto desktop_check
desktop_alt:
  StrCmp $DesktopLink "Emberlane (приложение)" 0 start_check
  StrCpy $Reference "$INSTDIR\shortcut-check\Emberlane (приложение).lnk"
desktop_check:
  StrCpy $CheckLink "$DESKTOP\$DesktopLink.lnk"
  Call un.IsSameLink
  StrCmp $R9 "1" 0 start_check
  Delete "$CheckLink"
start_check:
  ReadRegStr $StartLink HKCU "${UNINSTALLKEY}" "StartLink"
  StrCmp $StartLink "1" 0 link_cleanup
  StrCpy $Reference "$INSTDIR\shortcut-check\Emberlane.lnk"
  StrCpy $CheckLink "$SMPROGRAMS\Emberlane\Emberlane.lnk"
  Call un.IsSameLink
  StrCmp $R9 "1" 0 link_cleanup
  Delete "$CheckLink"
  RMDir "$SMPROGRAMS\Emberlane"
link_cleanup:
  Delete "$INSTDIR\shortcut-check\Emberlane.lnk"
  Delete "$INSTDIR\shortcut-check\Emberlane (приложение).lnk"
  RMDir "$INSTDIR\shortcut-check"
  !include "payload-remove.nsh"
  Delete "$INSTDIR\Emberlane.Installation"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALLKEY}"
SectionEnd
