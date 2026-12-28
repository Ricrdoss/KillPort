; Inno Setup 6 installer script for KillPort (Windows x64 / ARM64 via x64 emulation).
; Build locally:
;   go build -trimpath -o bin\killport.exe .\cmd\killport
;   "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" /DMyAppVersion=1.1.0 packaging\windows\killport.iss

#ifndef MyAppVersion
  #define MyAppVersion "0.0.0"
#endif

#ifndef MyBinaryPath
  #define MyBinaryPath "..\..\bin\killport.exe"
#endif

#ifndef MyOutputDir
  #define MyOutputDir "..\..\dist"
#endif

#ifndef MyOutputBaseFilename
  #define MyOutputBaseFilename "killport_" + MyAppVersion + "_windows_amd64_setup"
#endif

[Setup]
AppId={{8D6B4F7E-2A93-4C5E-9F1A-6E3B7D2C8A41}
AppName=KillPort
AppVersion={#MyAppVersion}
AppVerName=KillPort {#MyAppVersion}
AppPublisher=KillPort contributors
AppPublisherURL=https://github.com/Ricrdoss/KillPort
AppSupportURL=https://github.com/Ricrdoss/KillPort/issues
AppUpdatesURL=https://github.com/Ricrdoss/KillPort/releases
DefaultDirName={autopf}\KillPort
DefaultGroupName=KillPort
DisableProgramGroupPage=yes
LicenseFile=..\..\LICENSE
OutputDir={#MyOutputDir}
OutputBaseFilename={#MyOutputBaseFilename}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
ChangesEnvironment=yes
CloseApplications=yes
UninstallDisplayName=KillPort {#MyAppVersion}
UninstallDisplayIcon={app}\killport.exe
VersionInfoVersion={#MyAppVersion}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "czech"; MessagesFile: "compiler:Languages\Czech.isl"

[CustomMessages]
english.AdditionalOptions=Additional options:
czech.AdditionalOptions=Další možnosti:
english.AddToPath=Add KillPort to PATH (recommended, lets you run "killport" from any terminal)
czech.AddToPath=Přidat KillPort do PATH (doporučeno, umožní spouštět "killport" z libovolného terminálu)
english.CreateStartMenuIcon=Create a Start Menu shortcut
czech.CreateStartMenuIcon=Vytvořit zástupce v nabídce Start
english.CreateDesktopIcon=Create a Desktop shortcut
czech.CreateDesktopIcon=Vytvořit zástupce na ploše
english.LaunchKillPort=Launch KillPort
czech.LaunchKillPort=Spustit KillPort

[Tasks]
Name: "addtopath"; Description: "{cm:AddToPath}"; GroupDescription: "{cm:AdditionalOptions}"
Name: "startmenu"; Description: "{cm:CreateStartMenuIcon}"; GroupDescription: "{cm:AdditionalOptions}"
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalOptions}"; Flags: unchecked

[Files]
Source: "{#MyBinaryPath}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\KillPort"; Filename: "{app}\killport.exe"; Tasks: startmenu
Name: "{autodesktop}\KillPort"; Filename: "{app}\killport.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\killport.exe"; Description: "{cm:LaunchKillPort}"; Flags: nowait postinstall skipifsilent unchecked

[Code]
function EnvRootKey(): Integer;
begin
  if IsAdminInstallMode then
    Result := HKEY_LOCAL_MACHINE
  else
    Result := HKEY_CURRENT_USER;
end;

function EnvSubKey(): string;
begin
  if IsAdminInstallMode then
    Result := 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment'
  else
    Result := 'Environment';
end;

function NormalizeDir(const Dir: string): string;
begin
  Result := Trim(Dir);
  if (Length(Result) >= 2) and (Result[1] = '"') and (Result[Length(Result)] = '"') then
    Result := Copy(Result, 2, Length(Result) - 2);
  Result := RemoveBackslashUnlessRoot(Trim(Result));
  Result := Lowercase(Result);
end;

function PathContains(const Paths, TargetDir: string): Boolean;
var
  Remaining, Entry, NormTarget: string;
  SepPos: Integer;
begin
  Result := False;
  NormTarget := NormalizeDir(TargetDir);
  if NormTarget = '' then
    Exit;

  Remaining := Paths;
  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Copy(Remaining, 1, SepPos - 1);
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Remaining;
      Remaining := '';
    end;

    if NormalizeDir(Entry) = NormTarget then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

procedure AddDirToPath(const TargetDir: string);
var
  OrigPath, NewPath, CleanTarget: string;
begin
  CleanTarget := RemoveBackslashUnlessRoot(Trim(TargetDir));
  if CleanTarget = '' then
    Exit;

  if not RegQueryStringValue(EnvRootKey(), EnvSubKey(), 'Path', OrigPath) then
    OrigPath := '';

  if PathContains(OrigPath, CleanTarget) then
    Exit;

  NewPath := Trim(OrigPath);
  if NewPath = '' then
    NewPath := CleanTarget
  else if NewPath[Length(NewPath)] = ';' then
    NewPath := NewPath + CleanTarget
  else
    NewPath := NewPath + ';' + CleanTarget;

  RegWriteExpandStringValue(EnvRootKey(), EnvSubKey(), 'Path', NewPath);
end;

procedure RemoveDirFromPath(const TargetDir: string);
var
  OrigPath, Remaining, Entry, NewPath, NormTarget: string;
  SepPos: Integer;
  Changed: Boolean;
begin
  NormTarget := NormalizeDir(TargetDir);
  if NormTarget = '' then
    Exit;

  if not RegQueryStringValue(EnvRootKey(), EnvSubKey(), 'Path', OrigPath) then
    Exit;

  Remaining := OrigPath;
  NewPath := '';
  Changed := False;

  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Copy(Remaining, 1, SepPos - 1);
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Remaining;
      Remaining := '';
    end;

    if NormalizeDir(Entry) = NormTarget then
    begin
      Changed := True;
    end
    else if Trim(Entry) <> '' then
    begin
      if NewPath = '' then
        NewPath := Entry
      else
        NewPath := NewPath + ';' + Entry;
    end;
  end;

  if Changed then
    RegWriteExpandStringValue(EnvRootKey(), EnvSubKey(), 'Path', NewPath);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and WizardIsTaskSelected('addtopath') then
    AddDirToPath(ExpandConstant('{app}'));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    RemoveDirFromPath(ExpandConstant('{app}'));
end;
