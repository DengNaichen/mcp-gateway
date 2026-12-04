!include "LogicLib.nsh"

!macro GatewayManageCLI Command
  ${If} ${FileExists} "$INSTDIR\mgw-dev.exe"
    nsExec::ExecToLog '"$INSTDIR\mgw-dev.exe" ${Command}'
  ${Else}
    nsExec::ExecToLog '"$INSTDIR\mgw.exe" ${Command}'
  ${EndIf}
  Pop $0
  ${If} $0 != 0
    DetailPrint "Could not update the user PATH (exit $0)."
    SetErrorLevel 1
  ${EndIf}
!macroend

!macro customInstall
  !insertmacro GatewayManageCLI "__installer-add-path"
!macroend

!macro customUnInstall
  !insertmacro GatewayManageCLI "__installer-remove-path"
!macroend
