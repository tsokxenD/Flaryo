Unicode true
!ifndef APP_VERSION
!define APP_VERSION "1.0.0"
!endif
RequestExecutionLevel user
SetCompressor /SOLID zlib
BrandingText "Flaryo · Установка для текущего пользователя"
Name "Flaryo"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Flaryo"
ManifestDPIAware true
InstallColors F5F2EF 252426
InstProgressFlags smooth colored
ShowInstDetails nevershow
VIProductVersion "${APP_VERSION}.0"
VIAddVersionKey /LANG=1049 "ProductName" "Flaryo"
VIAddVersionKey /LANG=1049 "FileVersion" "${APP_VERSION}"
VIAddVersionKey /LANG=1049 "LegalCopyright" "Flaryo; лицензии компонентов входят в комплект."
VIAddVersionKey /LANG=1049 "FileDescription" "Установщик Flaryo для Windows x64"
VIAddVersionKey /LANG=1049 "OriginalFilename" "Flaryo-Setup.exe"

!include MUI2.nsh
!include x64.nsh
!define UNINSTALLKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Emberlane.Desktop"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define RUNNAME "Emberlane.Desktop"
!define OWNER "Emberlane.UserInstall.1"
!define MUI_ICON "${PAYLOAD}\Emberlane.ico"
!define MUI_UNICON "${PAYLOAD}\Emberlane.ico"
!include nsDialogs.nsh
!include FileFunc.nsh
!define MUI_BGCOLOR "252426"
!define MUI_TEXTCOLOR "F5F2EF"
!define MUI_CUSTOMFUNCTION_GUIINIT FlaryoFrame
!define MUI_WELCOMEFINISHPAGE_BITMAP "ui/flaryo-rail.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP_STRETCH FitControl
!define MUI_INSTFILESPAGE_COLORS "F5F2EF 252426"
Var FlDesktop
Var FlStartup
Var FlStart
Var FlUpgrade
Var FlRegistryLocation
Var FlStartupConflict
Var FlFinishText
Var FlValid
Var FlPane
Var FlBitmap
Var FlPathControl
Var FlBrowse
Var FlDeskControl
Var FlRunControl
Var FlStartControl
Var FlFontTitle
Var FlFontCaption
Var FlFontStrong
Page custom FlaryoOptions FlaryoOptionsLeave
!define MUI_PAGE_CUSTOMFUNCTION_SHOW FlaryoProgress
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "Flaryo установлен"
!define MUI_FINISHPAGE_TEXT "$FlFinishText"
!define MUI_FINISHPAGE_TEXT_LARGE
!define MUI_FINISHPAGE_RUN "$INSTDIR\Emberlane.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Открыть Flaryo"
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
  StrCpy $INSTDIR "$LOCALAPPDATA\Programs\Flaryo"
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP|MB_OK "Требуется Windows 10/11 x64." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  SetRegView 64
  FindWindow $0 "EmberlaneNotifyWindow" "Emberlane"
  ${If} $0 <> 0
    MessageBox MB_ICONEXCLAMATION|MB_OK "Закрой Flaryo (или Emberlane, если обновляешь старую версию) через его меню возле часов: «Выйти». Затем снова запусти установщик." /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  Call FlaryoInitChoices
  Call FlaryoValidateTarget
  StrCmp $FlValid "1" +4
  MessageBox MB_ICONSTOP|MB_OK "Папка установки занята или не принадлежит этой копии. Ничего не изменено." /SD IDOK
  SetErrorLevel 1
  Abort
FunctionEnd

Section "Flaryo" install
  SetShellVarContext current
  SetRegView 64
  ; Silent installs also check, and interactive installs re-check after the picker.
  Call FlaryoValidateTarget
  StrCmp $FlValid "1" +4
  MessageBox MB_ICONSTOP|MB_OK "Папка изменилась. Установка остановлена." /SD IDOK
  SetErrorLevel 1
  Abort
  SetOverwrite on
  !include "payload-install.nsh"
  SetOutPath "$INSTDIR"
  StrCpy $9 '"$INSTDIR\Emberlane.exe" "%1"'
  ReadRegStr $8 HKCU "Software\Classes\emberlane\shell\open\command" ""
  ${If} $8 == ""
  ${OrIf} $8 == $9
    WriteRegStr HKCU "Software\Classes\emberlane" "" "URL:Flaryo Import"
    WriteRegStr HKCU "Software\Classes\emberlane" "URL Protocol" ""
    WriteRegStr HKCU "Software\Classes\emberlane\shell\open\command" "" '$9'
  ${EndIf}

  WriteUninstaller "$INSTDIR\Uninstall.exe"
  FileOpen $0 "$INSTDIR\Emberlane.Installation" w
  FileWrite $0 "${OWNER}"
  FileClose $0
  WriteRegStr HKCU "${UNINSTALLKEY}" "DisplayName" "Flaryo"
  WriteRegStr HKCU "${UNINSTALLKEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINSTALLKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALLKEY}" "DisplayIcon" "$INSTDIR\Emberlane.ico"
  WriteRegStr HKCU "${UNINSTALLKEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${UNINSTALLKEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegDWORD HKCU "${UNINSTALLKEY}" "EstimatedSize" 46500
  WriteRegDWORD HKCU "${UNINSTALLKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALLKEY}" "NoRepair" 1


  ; Remove a legacy shortcut only when our original installer recorded ownership
  ; AND its complete bytes still match our saved original. Never delete user replacements.
  ReadRegStr $DesktopLink HKCU "${UNINSTALLKEY}" "DesktopLink"
  StrCmp $DesktopLink "Emberlane" old_desk_check 0
  StrCmp $DesktopLink "Emberlane (приложение)" old_desk_check old_start
old_desk_check:
  StrCpy $CheckLink "$DESKTOP\$DesktopLink.lnk"
  StrCpy $Reference "$INSTDIR\shortcut-check\$DesktopLink.lnk"
  Call IsSameLink
  StrCmp $R9 "1" 0 old_start
  Delete "$CheckLink"
old_start:
  ReadRegStr $StartLink HKCU "${UNINSTALLKEY}" "StartLink"
  StrCmp $StartLink "1" 0 old_done
  StrCpy $CheckLink "$SMPROGRAMS\Emberlane\Emberlane.lnk"
  StrCpy $Reference "$INSTDIR\shortcut-check\Emberlane.lnk"
  Call IsSameLink
  StrCmp $R9 "1" 0 old_done
  Delete "$CheckLink"
  RMDir "$SMPROGRAMS\Emberlane"
old_done:
  ; Exact copied reference, used to avoid deleting a replaced personal shortcut.
  CreateDirectory "$INSTDIR\shortcut-check"
  IfFileExists "$INSTDIR\shortcut-check\Flaryo.lnk" linkref_ready 0
  CreateShortCut "$INSTDIR\shortcut-check\Flaryo.lnk" "$INSTDIR\Emberlane.exe" "" "$INSTDIR\Emberlane.ico" 0 SW_SHOWNORMAL "" "Flaryo"
linkref_ready:
  StrCmp $FlDesktop "1" desk_selected
  Call FlaryoRemoveOwnedDesktop
  Goto links_start
desk_selected:
  ReadRegStr $DesktopLink HKCU "${UNINSTALLKEY}" "DesktopLink"
  StrCmp $DesktopLink "Flaryo" desk_registered 0
  StrCmp $DesktopLink "Flaryo (приложение)" desk_registered desk_pick
desk_registered:
  IfFileExists "$DESKTOP\$DesktopLink.lnk" links_start desk_copy
desk_pick:
  StrCpy $DesktopLink "Flaryo"
  IfFileExists "$DESKTOP\$DesktopLink.lnk" 0 desk_create
  StrCpy $DesktopLink "Flaryo (приложение)"
  IfFileExists "$DESKTOP\$DesktopLink.lnk" links_start 0
desk_create:
  StrCmp $DesktopLink "Flaryo" desk_copy 0
  IfFileExists "$INSTDIR\shortcut-check\Flaryo (приложение).lnk" desk_copy 0
  CreateShortCut "$INSTDIR\shortcut-check\Flaryo (приложение).lnk" "$INSTDIR\Emberlane.exe" "" "$INSTDIR\Emberlane.ico" 0 SW_SHOWNORMAL "" "Flaryo"
desk_copy:
  ClearErrors
  CopyFiles /SILENT /FILESONLY "$INSTDIR\shortcut-check\$DesktopLink.lnk" "$DESKTOP"
  IfErrors links_start
  WriteRegStr HKCU "${UNINSTALLKEY}" "DesktopLink" "$DesktopLink"

links_start:
  StrCmp $FlStart "1" fl_start_link_selected
  Call FlaryoRemoveOwnedStartLink
  Goto done
fl_start_link_selected:
  CreateDirectory "$SMPROGRAMS\Flaryo"
  ReadRegStr $StartLink HKCU "${UNINSTALLKEY}" "StartLink"
  StrCmp $StartLink "Flaryo" 0 fl_check_start_dest
  IfFileExists "$SMPROGRAMS\Flaryo\Flaryo.lnk" done fl_copy_start
fl_check_start_dest:
  IfFileExists "$SMPROGRAMS\Flaryo\Flaryo.lnk" done 0
  ClearErrors
fl_copy_start:
  ClearErrors
  CopyFiles /SILENT /FILESONLY "$INSTDIR\shortcut-check\Flaryo.lnk" "$SMPROGRAMS\Flaryo"
  IfErrors done
  WriteRegStr HKCU "${UNINSTALLKEY}" "StartLink" "Flaryo"
done:
  Call FlaryoCommitStartup
  StrCpy $FlFinishText "Всё готово. Для подключения откройте Flaryo и нажмите кнопку запуска. Для интерфейса нужен Microsoft Edge WebView2."
SectionEnd

Function un.onInit
  SetShellVarContext current
  SetRegView 64
  ; NSIS keeps the original install directory when the uninstaller runs its
  ; temporary copy. Never replace it with an untrusted registry destination.
  StrCpy $0 $INSTDIR 1 1
  StrCmp $0 ":" 0 not_owned
  ${GetFileName} "$INSTDIR" $0
  StrCmp $0 "Flaryo" fl_un_name
  StrCmp $INSTDIR "$LOCALAPPDATA\Programs\Emberlane" 0 not_owned
fl_un_name:
  StrCpy $0 "$INSTDIR"
  System::Call 'kernel32::GetFileAttributesW(w r0)i.r0'
  IntOp $1 $0 & 0x410
  StrCmp $1 "16" 0 not_owned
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
  MessageBox MB_ICONEXCLAMATION|MB_OK "Закрой Flaryo (или Emberlane, если обновляешь старую версию) через меню возле часов: «Выйти». Затем повтори удаление." /SD IDOK
  SetErrorLevel 1
  Abort
not_owned:
  MessageBox MB_ICONSTOP|MB_OK "Установленная копия этого профиля не найдена. Ничего не было удалено." /SD IDOK
  SetErrorLevel 1
  Abort
un_ready:
FunctionEnd

!macro OwnedLinkVerifier PREFIX
Function ${PREFIX}IsSameLink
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
!macroend
!insertmacro OwnedLinkVerifier ""
!insertmacro OwnedLinkVerifier "un."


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
  StrCmp $DesktopLink "Flaryo" desktop_primary desktop_alt
desktop_primary:
  StrCpy $Reference "$INSTDIR\shortcut-check\Flaryo.lnk"
  Goto desktop_check
desktop_alt:
  StrCmp $DesktopLink "Flaryo (приложение)" 0 start_check
  StrCpy $Reference "$INSTDIR\shortcut-check\Flaryo (приложение).lnk"
desktop_check:
  StrCpy $CheckLink "$DESKTOP\$DesktopLink.lnk"
  Call un.IsSameLink
  StrCmp $R9 "1" 0 start_check
  Delete "$CheckLink"
start_check:
  ReadRegStr $StartLink HKCU "${UNINSTALLKEY}" "StartLink"
  StrCmp $StartLink "Flaryo" 0 link_cleanup
  StrCpy $Reference "$INSTDIR\shortcut-check\Flaryo.lnk"
  StrCpy $CheckLink "$SMPROGRAMS\Flaryo\Flaryo.lnk"
  Call un.IsSameLink
  StrCmp $R9 "1" 0 link_cleanup
  Delete "$CheckLink"
  RMDir "$SMPROGRAMS\Flaryo"
link_cleanup:
  Delete "$INSTDIR\shortcut-check\Flaryo.lnk"
  Delete "$INSTDIR\shortcut-check\Flaryo (приложение).lnk"
  Delete "$INSTDIR\shortcut-check\Emberlane.lnk"
  Delete "$INSTDIR\shortcut-check\Emberlane (приложение).lnk"
  RMDir "$INSTDIR\shortcut-check"
  !include "payload-remove.nsh"
  Delete "$INSTDIR\Emberlane.Installation"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALLKEY}"
SectionEnd

!include "flaryo-setup-ui.nsh"
