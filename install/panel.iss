#define MyAppName "OVPN Panel"
#ifndef MyAppVersion
  #define MyAppVersion "0.1.0"
#endif
#define MyAppExeName "ovpn-panel.exe"
#define MyAppPublisher "OpenVPN Panel Project"

[Setup]
AppId={{9F8A5C2B-3E44-4B9A-8C6D-0A1B2C3D4E5F}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\OVPN Panel
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=..\dist
OutputBaseFilename=setup-ovpn-panel-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayName={#MyAppName}

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Files]
Source: "..\bin\ovpn-panel.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\bin\auth-verify.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional icons:"

[Run]
Filename: "{code:GetPanelUrl}"; Description: "Open panel in the browser"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{app}\{#MyAppExeName}"; Parameters: "-service remove"; Flags: runhidden waituntilterminated

[Code]
var
  PortPage: TInputQueryWizardPage;
  AdminPage: TInputQueryWizardPage;

function GetRandomSecret(Len: Integer): string;
var
  Chars: string;
  i: Integer;
begin
  Chars := 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789';
  SetLength(Result, Len);
  for i := 1 to Len do
    Result[i] := Chars[Random(Length(Chars)) + 1];
end;

function GetPanelUrl(Param: string): string;
begin
  Result := 'http://localhost:' + PortPage.Values[0];
end;

procedure InitializeWizard;
begin
  Randomize;

  PortPage := CreateInputQueryPage(wpSelectTasks,
    'Configuration', 'Web panel settings',
    'Choose the port the web interface will listen on.');
  PortPage.Add('Port:', False);
  PortPage.Values[0] := '8080';

  AdminPage := CreateInputQueryPage(PortPage.ID,
    'Administrator account', 'Create the first admin user',
    'You will log in to the panel with these credentials.');
  AdminPage.Add('Username:', False);
  AdminPage.Add('Password:', True);
  AdminPage.Values[0] := 'admin';
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  AppDir, Secret, Port, ConfContent, AdminCmd: string;
  ResultCode: Integer;
  Ok: Boolean;
begin
  if CurStep = ssPostInstall then
  begin
    AppDir := ExpandConstant('{app}');
    Secret := GetRandomSecret(64);
    Port := PortPage.Values[0];
    if Port = '' then
      Port := '8080';

    ConfContent := 'jwt_secret=' + Secret + #13#10 +
                   'addr=:' + Port + #13#10 +
                   'db=' + AppDir + '\data\panel.db' + #13#10 +
                   'pki=' + AppDir + '\pki' + #13#10 +
                   'mgmt=127.0.0.1:7505' + #13#10;
    SaveStringToFile(AppDir + '\panel.conf', ConfContent, False);

    AdminCmd := '-create-admin ' + AdminPage.Values[0] + ':' + AdminPage.Values[1] +
                ' -db "' + AppDir + '\data\panel.db" -pki "' + AppDir + '\pki"';
    Ok := Exec(AppDir + '\ovpn-panel.exe', AdminCmd, '', SW_HIDE,
      ewWaitUntilTerminated, ResultCode);
    if not Ok then
      MsgBox('Could not create the admin account.', mbError, MB_OK);

    Ok := Exec(AppDir + '\ovpn-panel.exe',
      '-service install -config "' + AppDir + '\panel.conf"', '', SW_HIDE,
      ewWaitUntilTerminated, ResultCode);
    if not Ok then
      MsgBox('Could not install the Windows service.', mbError, MB_OK);
  end;
end;