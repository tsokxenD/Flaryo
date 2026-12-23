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
