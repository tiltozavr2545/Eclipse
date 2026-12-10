Unicode true
ManifestDPIAware true
RequestExecutionLevel user
Name "Eclipse"
OutFile "${OUTPUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\Eclipse"
SetCompressor /SOLID zlib

!include "MUI2.nsh"
!include "x64.nsh"

!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Eclipse"
!define MUI_ICON "${PAYLOAD_DIR}/eclipse.ico"
!define MUI_UNICON "${PAYLOAD_DIR}/eclipse.ico"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Eclipse.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!define MUI_FINISHPAGE_RUN_TEXT "Запустить Eclipse"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "Для этой сборки нужна 64-битная Windows."
    Abort
  ${EndIf}
  SetShellVarContext current
  SetRegView 64
FunctionEnd

Section "Eclipse" Main
  SectionIn RO
  SetOutPath "$INSTDIR"
  File /r "${PAYLOAD_DIR}/*"
  ; Keep the live configuration out of the generated uninstall manifest.
  SetOutPath "$INSTDIR\Sunshine"
  SetOverwrite off
  File /oname=eclipse.conf "${SUNSHINE_CONFIG}"
  SetOverwrite on
  SetOutPath "$INSTDIR"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Eclipse.lnk" "$INSTDIR\Eclipse.exe" "" "$INSTDIR\eclipse.ico"
  ReadRegDWORD $0 HKCU "${UNINSTALL_KEY}" "DesktopShortcut"
  ${If} $0 == 1
  ${AndIf} ${FileExists} "$DESKTOP\Eclipse.lnk"
    CreateShortcut "$DESKTOP\Eclipse.lnk" "$INSTDIR\Eclipse.exe" "" "$INSTDIR\eclipse.ico"
  ${EndIf}
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Eclipse"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\eclipse.ico"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Section /o "Ярлык на рабочем столе" DesktopShortcut
  SetOutPath "$INSTDIR"
  ClearErrors
  CreateShortcut "$DESKTOP\Eclipse.lnk" "$INSTDIR\Eclipse.exe" "" "$INSTDIR\eclipse.ico"
  ${IfNot} ${Errors}
    WriteRegDWORD HKCU "${UNINSTALL_KEY}" "DesktopShortcut" 1
  ${EndIf}
SectionEnd

Function un.onInit
  SetShellVarContext current
  SetRegView 64
FunctionEnd

Section "Uninstall"
  ReadRegDWORD $0 HKCU "${UNINSTALL_KEY}" "DesktopShortcut"
  ${If} $0 == 1
    Delete "$DESKTOP\Eclipse.lnk"
  ${EndIf}
  Delete "$SMPROGRAMS\Eclipse.lnk"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$INSTDIR\Eclipse.cmd"
  !include "${UNINSTALL_MANIFEST}"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  RMDir "$INSTDIR"
SectionEnd
