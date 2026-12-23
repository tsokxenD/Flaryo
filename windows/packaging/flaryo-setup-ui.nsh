; Front-end only; extraction, ownership marker and uninstall registry identity stay native.
!macro FlLabel X Y W H TEXT COLOR FONT
  ${NSD_CreateLabel} ${X} ${Y} ${W} ${H} "${TEXT}"
  Pop $0
  SetCtlColors $0 ${COLOR} 252426
  SendMessage $0 ${WM_SETFONT} ${FONT} 0
!macroend

Function FlaryoInitChoices
  StrCpy $FlDesktop 1
  StrCpy $FlStartup 0
  StrCpy $FlStart 1
  StrCpy $FlUpgrade 0
  StrCpy $FlStartupConflict 0
  ReadRegStr $FlRegistryLocation HKCU "${UNINSTALLKEY}" "InstallLocation"
  ${If} $FlRegistryLocation != ""
    ; An upgrade never moves the registered installation or creates a second copy.
    StrCpy $FlUpgrade 1
    StrCpy $INSTDIR "$FlRegistryLocation"
    StrCpy $FlDesktop 0
    StrCpy $FlStart 0
    ReadRegStr $0 HKCU "${UNINSTALLKEY}" "StartLink"
    StrCmp $0 "Flaryo" fl_init_current_start
    StrCmp $0 "1" fl_init_old_start fl_init_desk
fl_init_current_start:
    IfFileExists "$SMPROGRAMS\Flaryo\Flaryo.lnk" fl_init_has_start fl_init_desk
fl_init_old_start:
    IfFileExists "$SMPROGRAMS\Emberlane\Emberlane.lnk" fl_init_has_start fl_init_desk
fl_init_has_start:
    StrCpy $FlStart 1
fl_init_desk:
    ReadRegStr $0 HKCU "${UNINSTALLKEY}" "DesktopLink"
    StrCmp $0 "Flaryo" fl_init_link 0
    StrCmp $0 "Flaryo (приложение)" fl_init_link 0
    StrCmp $0 "Emberlane" fl_init_link 0
    StrCmp $0 "Emberlane (приложение)" fl_init_link fl_init_run
fl_init_link:
    IfFileExists "$DESKTOP\$0.lnk" 0 fl_init_run
    StrCpy $FlDesktop 1
  ${EndIf}
fl_init_run:
  ReadRegStr $0 HKCU "${RUNKEY}" "${RUNNAME}"
  StrCmp $0 "" fl_init_done 0
  StrCmp $0 '$\"$INSTDIR\Emberlane.exe$\"' 0 fl_init_other
  StrCpy $FlStartup 1
  Goto fl_init_done
fl_init_other:
  StrCpy $FlStartupConflict 1
fl_init_done:
FunctionEnd

Function FlaryoValidateTarget
  StrCpy $FlValid 0
  ; Only fixed local drives and our own app-named leaf. A fresh installation
  ; cannot be pointed into an existing directory that contains someone else's files.
  StrCpy $0 $INSTDIR 1 1
  StrCmp $0 ":" 0 fl_validate_done
  StrCpy $0 $INSTDIR 1 2
  StrCmp $0 "\" 0 fl_validate_done
  ${GetRoot} "$INSTDIR" $0
  StrCpy $0 "$0\"
  System::Call 'kernel32::GetDriveTypeW(w r0)i.r1'
  StrCmp $1 "3" 0 fl_validate_done
  ${GetFileName} "$INSTDIR" $0
  StrCmp $0 "Flaryo" fl_validate_name
  StrCmp $INSTDIR "$LOCALAPPDATA\Programs\Emberlane" 0 fl_validate_done
fl_validate_name:
  StrLen $0 "$INSTDIR\tor-runtime\tor\pluggable_transports\lyrebird.exe"
  IntCmp $0 247 fl_validate_done 0 fl_validate_done
  StrCpy $0 "$INSTDIR"
  System::Call 'kernel32::GetFileAttributesW(w r0)i.r0?e'
  Pop $1
  StrCmp $0 "-1" 0 fl_validate_attrs
  StrCmp $1 "2" fl_validate_new
  StrCmp $1 "3" fl_validate_new fl_validate_done
fl_validate_attrs:
  IntOp $1 $0 & 0x410
  StrCmp $1 "16" 0 fl_validate_done
  StrCmp $FlUpgrade 1 fl_validate_owned
  ClearErrors
  FindFirst $1 $2 "$INSTDIR\*.*"
  IfErrors fl_validate_done
fl_validate_loop:
  StrCmp $2 "." fl_validate_next 0
  StrCmp $2 ".." fl_validate_next 0
  FindClose $1
  Return
fl_validate_next:
  ClearErrors
  FindNext $1 $2
  IfErrors 0 fl_validate_loop
  FindClose $1
fl_validate_new:
  StrCmp $FlUpgrade 1 fl_validate_done fl_validate_ok
fl_validate_owned:
  StrCmp $FlRegistryLocation "$INSTDIR" 0 fl_validate_done
  ClearErrors
  FileOpen $1 "$INSTDIR\Emberlane.Installation" r
  IfErrors fl_validate_done
  FileRead $1 $2
  FileClose $1
  StrCmp $2 "${OWNER}" 0 fl_validate_done
fl_validate_ok:
  StrCpy $FlValid 1
fl_validate_done:
FunctionEnd

Function FlaryoOptions
  nsDialogs::Create 1044
  Pop $FlPane
  StrCmp $FlPane "error" 0 +2
  Abort
  SetCtlColors $FlPane F5F2EF 252426
  ${NSD_CreateBitmap} 0u 0u 109u 193u ""
  Pop $0
  !insertmacro MUI_INTERNAL_FULLWINDOW_LOADWIZARDIMAGE "" $0 "$PLUGINSDIR\modern-wizard.bmp" $FlBitmap
  CreateFont $FlFontTitle "Segoe UI" 15 700
  CreateFont $FlFontCaption "Segoe UI" 8 600
  CreateFont $FlFontStrong "Segoe UI" 9 600
  !insertmacro FlLabel 119u 8u 195u 12u "ПАРАМЕТРЫ УСТАНОВКИ  /  ${APP_VERSION}" F78C50 $FlFontCaption
  !insertmacro FlLabel 119u 22u 195u 24u "Установка Flaryo" F7F4F0 $FlFontTitle
  !insertmacro FlLabel 119u 49u 198u 16u "Только для вашего профиля Windows." C9C1BE $FlFontCaption
  !insertmacro FlLabel 119u 71u 195u 12u "Расположение" F7F4F0 $FlFontStrong
  ${NSD_CreateText} 119u 85u 139u 15u "$INSTDIR"
  Pop $FlPathControl
  SendMessage $FlPathControl ${EM_SETREADONLY} 1 0
  SetCtlColors $FlPathControl E9E2DC 302E2F
  ${NSD_CreateButton} 262u 85u 51u 15u "Изменить…"
  Pop $FlBrowse
  ${NSD_OnClick} $FlBrowse FlaryoBrowse
  ${If} $FlUpgrade == 1
    EnableWindow $FlBrowse 0
  ${EndIf}
  !insertmacro FlLabel 119u 111u 194u 13u "Параметры" F7F4F0 $FlFontStrong
  ${NSD_CreateCheckbox} 119u 129u 194u 15u "Создать ярлык на рабочем столе"
  Pop $FlDeskControl
  ${NSD_CreateCheckbox} 119u 147u 194u 15u "Создать ярлык в меню «Пуск»"
  Pop $FlStartControl
  ${NSD_CreateCheckbox} 119u 165u 194u 15u "Запускать с Windows"
  Pop $FlRunControl
  SetCtlColors $FlDeskControl F5F2EF 252426
  SetCtlColors $FlRunControl F5F2EF 252426
  SetCtlColors $FlStartControl F5F2EF 252426
  ${NSD_SetState} $FlDeskControl $FlDesktop
  ${NSD_SetState} $FlRunControl $FlStartup
  ${NSD_SetState} $FlStartControl $FlStart
  ${If} $FlStartupConflict == 1
    EnableWindow $FlRunControl 0
    ${NSD_SetText} $FlRunControl "Автозапуск принадлежит другой копии"
  ${EndIf}
  Call muiPageLoadFullWindow
  GetDlgItem $0 $HWNDPARENT 1
  ${NSD_SetText} $0 "Установить"
  nsDialogs::Show
  Call muiPageUnloadFullWindow
  ${NSD_FreeImage} $FlBitmap
  System::Call 'gdi32::DeleteObject(p $FlFontTitle)'
  System::Call 'gdi32::DeleteObject(p $FlFontCaption)'
  System::Call 'gdi32::DeleteObject(p $FlFontStrong)'
FunctionEnd

Function FlaryoBrowse
  Pop $0
  StrCmp $FlUpgrade 1 fl_browse_done
  ${GetParent} "$INSTDIR" $1
  nsDialogs::SelectFolderDialog "Выберите родительскую папку. Внутри будет создана Flaryo." "$1"
  Pop $0
  StrCmp $0 error fl_browse_done
  StrCmp $0 "" fl_browse_done
  GetFullPathName $1 "$0\Flaryo"
  StrCpy $INSTDIR "$1"
  ${NSD_SetText} $FlPathControl "$INSTDIR"
fl_browse_done:
FunctionEnd

Function FlaryoOptionsLeave
  Call FlaryoValidateTarget
  ${If} $FlValid != 1
    MessageBox MB_ICONEXCLAMATION|MB_OK "Выберите локальную пустую папку с более коротким путём. Чужие установки не перезаписываются."
    Abort
  ${EndIf}
  ${NSD_GetState} $FlDeskControl $FlDesktop
  ${NSD_GetState} $FlRunControl $FlStartup
  ${NSD_GetState} $FlStartControl $FlStart
FunctionEnd

Function FlaryoProgress
  ; The native progress bar tracks actual extraction/install instructions.
  SetCtlColors $mui.InstFilesPage F5F2EF 252426
  SetCtlColors $mui.InstFilesPage.Text F5F2EF 252426
  System::Call 'uxtheme::SetWindowTheme(p $mui.InstFilesPage.ProgressBar,w "",w "")'
  SendMessage $mui.InstFilesPage.ProgressBar 0x0409 0 0x00508CF7
  SendMessage $mui.InstFilesPage.ProgressBar 0x2001 0 0x00352E2C
FunctionEnd

Function FlaryoRemoveOwnedDesktop
  ReadRegStr $DesktopLink HKCU "${UNINSTALLKEY}" "DesktopLink"
  StrCmp $DesktopLink "Flaryo" fl_desk_check
  StrCmp $DesktopLink "Flaryo (приложение)" fl_desk_check fl_desk_end
fl_desk_check:
  StrCpy $CheckLink "$DESKTOP\$DesktopLink.lnk"
  StrCpy $Reference "$INSTDIR\shortcut-check\$DesktopLink.lnk"
  Call IsSameLink
  StrCmp $R9 "1" 0 fl_desk_end
  Delete "$CheckLink"
fl_desk_end:
  DeleteRegValue HKCU "${UNINSTALLKEY}" "DesktopLink"
FunctionEnd

Function FlaryoCommitStartup
  ; Re-read immediately before writing so a foreign Run value is never replaced.
  ReadRegStr $0 HKCU "${RUNKEY}" "${RUNNAME}"
  StrCpy $1 '$\"$INSTDIR\Emberlane.exe$\"'
  StrCmp $0 "" fl_start_own
  StrCmp $0 $1 fl_start_own fl_start_done
fl_start_own:
  StrCmp $FlStartup 1 fl_start_enable
  StrCmp $0 $1 0 fl_start_done
  DeleteRegValue HKCU "${RUNKEY}" "${RUNNAME}"
  Goto fl_start_done
fl_start_enable:
  WriteRegStr HKCU "${RUNKEY}" "${RUNNAME}" "$1"
fl_start_done:
FunctionEnd

Function FlaryoRemoveOwnedStartLink
  ReadRegStr $StartLink HKCU "${UNINSTALLKEY}" "StartLink"
  StrCmp $StartLink "Flaryo" 0 fl_start_link_end
  StrCpy $CheckLink "$SMPROGRAMS\Flaryo\Flaryo.lnk"
  StrCpy $Reference "$INSTDIR\shortcut-check\Flaryo.lnk"
  Call IsSameLink
  StrCmp $R9 "1" 0 fl_start_link_end
  Delete "$CheckLink"
  RMDir "$SMPROGRAMS\Flaryo"
fl_start_link_end:
  DeleteRegValue HKCU "${UNINSTALLKEY}" "StartLink"
FunctionEnd

Function FlaryoFrame
  SetCtlColors $HWNDPARENT F5F2EF 252426
  ; Optional on Windows 10/11. Controls keep native tab/focus/Enter/Esc behavior.
  System::Call 'dwmapi::DwmSetWindowAttribute(p $HWNDPARENT, i 20, *i 1, i 4)'
FunctionEnd
