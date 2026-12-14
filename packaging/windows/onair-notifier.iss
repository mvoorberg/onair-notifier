; OnAir Notifier for Windows: a per-user installer, built with Inno Setup 6.
;
; It installs to %LOCALAPPDATA%\Programs\OnAir Notifier without asking for an
; administrator, adds a Start menu entry and an entry in Settings > Apps to
; remove it, and starts the notifier when it's done. Running a newer setup over
; an older one replaces it in place: it asks the running notifier to quit first.
;
; The notifier turns on start at login itself the first time it runs (and moves
; the login entry to wherever it now lives), so the installer leaves that alone;
; uninstalling removes it.
;
; Build: iscc /DAppVersion=1.2.3 /DSourceExe=path\to\onair-notifier.exe /O<out dir> onair-notifier.iss

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef SourceExe
  #define SourceExe "..\..\dist\onair-notifier.exe"
#endif
; Windows' file version must be numbers only: 1.2.3 from 1.2.3-dev.abc1234.
#define NumericVersion Copy(AppVersion, 1, Pos("-", AppVersion + "-") - 1)

[Setup]
; Keep this AppId forever: it is how Windows knows a newer setup is the same app.
AppId={{7B6F2C1E-4A55-4F7E-9D2B-0E8A3C5D6F41}
AppName=OnAir Notifier
AppVersion={#AppVersion}
AppVerName=OnAir Notifier {#AppVersion}
AppPublisher=BinaryOps Software Inc.
AppPublisherURL=https://on-air.binaryops.net/about
AppSupportURL=https://on-air.binaryops.net/about
VersionInfoVersion={#NumericVersion}
PrivilegesRequired=lowest
DefaultDirName={autopf}\OnAir Notifier
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
DisableWelcomePage=yes
UninstallDisplayName=OnAir Notifier
UninstallDisplayIcon={app}\onair-notifier.exe
; The notifier is stopped by the code below; Restart Manager would only ask about it.
CloseApplications=no
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes
OutputBaseFilename=OnAir-Notifier-{#AppVersion}-windows-setup

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "onair-notifier.exe"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\OnAir Notifier"; Filename: "{app}\onair-notifier.exe"

[Run]
; Also after a silent update (setup.exe /SILENT), so the notifier comes back.
Filename: "{app}\onair-notifier.exe"; Description: "Start OnAir Notifier"; Flags: nowait postinstall

[Code]
const
  RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
  RunValue = 'OnAir Notifier';

{ This person's running copies of the notifier, by program name: the downloads
  were named onair-notifier-<version>-windows-amd64.exe, the installed one
  onair-notifier.exe. Not this installer: OnAir-Notifier-<version>-windows-setup.exe
  and its .tmp start the same way, and stopping them stops the install. }
function NotifierPids(): TArrayOfInteger;
var
  Locator, Wmi, Procs, P: Variant;
  I, N: Integer;
  Name: String;
begin
  SetArrayLength(Result, 0);
  try
    Locator := CreateOleObject('WbemScripting.SWbemLocator');
    Wmi := Locator.ConnectServer('.', 'root\CIMV2');
    Procs := Wmi.ExecQuery('SELECT ProcessId, Name FROM Win32_Process WHERE Name LIKE ''onair-notifier%''');
    for I := 0 to Procs.Count - 1 do
    begin
      P := Procs.ItemIndex(I);
      Name := P.Name;
      Name := LowerCase(Name);
      if (Pos('setup', Name) = 0) and (Copy(Name, Length(Name) - 3, 4) = '.exe') then
      begin
        N := GetArrayLength(Result);
        SetArrayLength(Result, N + 1);
        Result[N] := P.ProcessId;
      end;
    end;
  except
    Log('Listing running copies failed: ' + GetExceptionMessage);
  end;
end;

procedure TaskKill(Pid: Integer; Force: Boolean);
var
  Args: String;
  Code: Integer;
begin
  Args := '/PID ' + IntToStr(Pid);
  if Force then
    Args := '/F ' + Args;
  Exec(ExpandConstant('{sys}\taskkill.exe'), Args, '', SW_HIDE, ewWaitUntilTerminated, Code);
  Log(Format('taskkill %s: %d', [Args, Code]));
end;

{ Asks each running copy to quit, as Windows does at sign-out, so it lets go of
  the sign and logs why it quit: Notifier is the program to do it with
  (onair-notifier.exe -quit closes the copies' tray windows, and insists after
  6 seconds). taskkill without /F can't: it closes another of their windows.
  Then insists on anything left. }
procedure StopNotifier(Notifier: String);
var
  Pids: TArrayOfInteger;
  I, Code: Integer;
begin
  if GetArrayLength(NotifierPids()) = 0 then
    Exit;
  if FileExists(Notifier) then
  begin
    Exec(Notifier, '-quit', '', SW_HIDE, ewWaitUntilTerminated, Code);
    Log(Format('%s -quit: %d', [Notifier, Code]));
  end;
  Pids := NotifierPids();
  for I := 0 to GetArrayLength(Pids) - 1 do
    TaskKill(Pids[I], True);
  Sleep(500); { let Windows let go of the file }
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Notifier: String;
begin
  { The new program, from this setup, does the asking: it knows how. }
  Notifier := '';
  try
    ExtractTemporaryFile('onair-notifier.exe');
    Notifier := ExpandConstant('{tmp}\onair-notifier.exe');
  except
    Log('Extracting the notifier failed: ' + GetExceptionMessage);
  end;
  StopNotifier(Notifier);
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    StopNotifier(ExpandConstant('{app}\onair-notifier.exe'));
    { Start at login, which the notifier turned on itself. Its settings and
      pairing stay, so installing it again picks up where it left off. }
    RegDeleteValue(HKEY_CURRENT_USER, RunKey, RunValue);
  end;
end;
