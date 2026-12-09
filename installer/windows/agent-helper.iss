; Instalador de Windows de Agent Helper (TASK-046, ADR-0047, ADR-0052).
; Se compila con scripts/build-windows-setup.ps1, que define estas macros:
;   AppVersion   versión que se sella en el binario y se muestra al instalar
;   SourceBin    carpeta con agentd.exe, agentd-host.exe, uv.exe y uvx.exe
;   SourceRoot   raíz del repositorio (THIRD_PARTY_NOTICES.txt, kit/licencias)
;   ExtensionIds ids de las extensiones autorizadas, separados por comas
;   OutputDir    dónde dejar el .exe
;   OutputBase   nombre del .exe sin extensión
;   TargetArch   x64compatible o arm64
;
; Se instala solo para el usuario actual (PrivilegesRequired=lowest): sin
; permisos de administrador y sin tocar nada de otros usuarios. La carpeta de
; datos del motor (%LOCALAPPDATA%\agent-helper) no la toca el instalador: al
; actualizar se conservan chats, ajustes, licencia y prueba gratuita.

#define HostName "io.github.diegobermudez03.agent_helper"

[Setup]
AppId={{8E3B4C21-6E6F-4E2E-9F2D-5A1C7E9D4B10}
AppName=Agent Helper
AppVersion={#AppVersion}
AppVerName=Agent Helper {#AppVersion}
AppPublisher=Juan Diego Bermúdez Jiménez
; La versión del archivo tiene que ser numérica; AppVersion lleva la de
; verdad (con el commit y la fecha).
VersionInfoVersion=0.1.0
DefaultDirName={localappdata}\Programs\AgentHelper
DefaultGroupName=Agent Helper
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=no
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed={#TargetArch}
ArchitecturesInstallIn64BitMode={#TargetArch}
OutputDir={#OutputDir}
OutputBaseFilename={#OutputBase}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
UninstallDisplayName=Agent Helper
UninstallDisplayIcon={app}\bin\agentd.exe
CloseApplications=no
LicenseFile=
InfoBeforeFile=

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
Name: "es"; MessagesFile: "compiler:Languages\Spanish.isl"
Name: "ptbr"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"
Name: "fr"; MessagesFile: "compiler:Languages\French.isl"

[CustomMessages]
; ADR-0048: los cuatro idiomas de la interfaz.
en.WelcomeText=Agent Helper lets the AI chat you already use in Chrome work with the files on this computer. This installs its local engine for your user only: no administrator password and nothing outside your profile.%n%nIf Agent Helper was already installed, it is updated and your chats, settings, licence and connectors are kept.
es.WelcomeText=Agent Helper deja que el chat de IA que ya usas en Chrome trabaje con los archivos de este equipo. Esto instala su motor local solo para tu usuario: sin contraseña de administrador y sin tocar nada fuera de tu perfil.%n%nSi Agent Helper ya estaba instalado, se actualiza y conserva tus chats, ajustes, licencia y conectores.
ptbr.WelcomeText=O Agent Helper deixa o chat de IA que você já usa no Chrome trabalhar com os arquivos deste computador. Isto instala o motor local só para o seu usuário: sem senha de administrador e sem mexer em nada fora do seu perfil.%n%nSe o Agent Helper já estava instalado, ele é atualizado e seus chats, ajustes, licença e conectores são mantidos.
fr.WelcomeText=Agent Helper permet au chat d'IA que vous utilisez déjà dans Chrome de travailler avec les fichiers de cet ordinateur. Ceci installe son moteur local pour votre compte uniquement : sans mot de passe administrateur et sans rien toucher en dehors de votre profil.%n%nSi Agent Helper était déjà installé, il est mis à jour et vos conversations, réglages, licence et connecteurs sont conservés.

en.DoneText=Agent Helper is installed. Open Chrome, add the extension and the side panel will connect on its own.
es.DoneText=Agent Helper quedó instalado. Abre Chrome, añade la extensión y el panel lateral se conectará solo.
ptbr.DoneText=O Agent Helper foi instalado. Abra o Chrome, adicione a extensão e o painel lateral vai se conectar sozinho.
fr.DoneText=Agent Helper est installé. Ouvrez Chrome, ajoutez l'extension et le panneau latéral se connectera tout seul.

en.AskDeleteData=Do you also want to delete Agent Helper's data (chats, settings, licence and connector keys)?%n%nChoose No to keep everything for when you install it again. Your own folders and files are never deleted.
es.AskDeleteData=¿Quieres borrar también los datos de Agent Helper (chats, ajustes, licencia y claves de los conectores)?%n%nElige No para conservarlo todo por si lo vuelves a instalar. Tus carpetas y tus archivos nunca se borran.
ptbr.AskDeleteData=Você também quer apagar os dados do Agent Helper (chats, ajustes, licença e chaves dos conectores)?%n%nEscolha Não para manter tudo caso instale de novo. Suas pastas e seus arquivos nunca são apagados.
fr.AskDeleteData=Voulez-vous aussi supprimer les données d'Agent Helper (conversations, réglages, licence et clés des connecteurs) ?%n%nChoisissez Non pour tout conserver en cas de réinstallation. Vos dossiers et vos fichiers ne sont jamais supprimés.

en.HostFailed=The engine bridge does not start on this computer, so Chrome would not be able to use Agent Helper. The installation was undone.
es.HostFailed=El puente con el motor no arranca en este equipo, así que Chrome no podría usar Agent Helper. La instalación se deshizo.
ptbr.HostFailed=A ponte com o motor não inicia neste computador, então o Chrome não conseguiria usar o Agent Helper. A instalação foi desfeita.
fr.HostFailed=Le pont avec le moteur ne démarre pas sur cet ordinateur, Chrome ne pourrait donc pas utiliser Agent Helper. L'installation a été annulée.

[Files]
Source: "{#SourceBin}\agentd.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "{#SourceBin}\agentd-host.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "{#SourceBin}\uv.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "{#SourceBin}\uvx.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "{#SourceRoot}\THIRD_PARTY_NOTICES.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceRoot}\kit\licencias\*"; DestDir: "{app}\licenses"; Flags: ignoreversion

[Registry]
; Chrome busca los hosts de Native Messaging en el registro del usuario.
Root: HKCU; Subkey: "Software\Google\Chrome\NativeMessagingHosts\{#HostName}"; \
  ValueType: string; ValueName: ""; ValueData: "{app}\{#HostName}.json"; \
  Flags: uninsdeletekey

[UninstallDelete]
Type: files; Name: "{app}\{#HostName}.json"
Type: files; Name: "{app}\VERSION"
Type: dirifempty; Name: "{app}\bin"
Type: dirifempty; Name: "{app}"

[Code]
const
  HostName = '{#HostName}';

// StopEngine cierra el motor y los puentes de ESTA instalación (los de otra
// carpeta no se tocan). En Windows no se puede reemplazar un .exe en uso.
procedure StopEngine(Dir: string);
var
  Code: Integer;
  Cmd: string;
begin
  // Sin comillas dobles en el guion: va dentro de -Command "…".
  Cmd := 'Get-CimInstance Win32_Process' +
    ' | Where-Object { ($_.Name -eq ''agentd.exe'' -or $_.Name -eq ''agentd-host.exe'')' +
    ' -and $_.ExecutablePath -and $_.ExecutablePath.StartsWith(''' + Dir + ''') }' +
    ' | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }';
  Exec(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoLogo -NonInteractive -NoProfile -ExecutionPolicy Bypass -Command "' + Cmd + '"',
    '', SW_HIDE, ewWaitUntilTerminated, Code);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopEngine(ExpandConstant('{app}'));
  Result := '';
end;

// OriginsJson arma el allowed_origins del manifiesto con los ids que dio
// quien compiló el instalador.
function OriginsJson(): string;
var
  Ids, Id: string;
  P: Integer;
begin
  Ids := '{#ExtensionIds}';
  Result := '';
  while Ids <> '' do
  begin
    P := Pos(',', Ids);
    if P = 0 then
    begin
      Id := Ids;
      Ids := '';
    end
    else
    begin
      Id := Copy(Ids, 1, P - 1);
      Ids := Copy(Ids, P + 1, Length(Ids));
    end;
    if Id <> '' then
    begin
      if Result <> '' then
        Result := Result + ', ';
      Result := Result + '"chrome-extension://' + Id + '/"';
    end;
  end;
end;

// JsonPath escapa una ruta de Windows para una cadena JSON: cada barra
// invertida va doble.
function JsonPath(P: string): string;
begin
  Result := P;
  StringChangeEx(Result, '\', '\\', True);
end;

// WriteHostManifest deja el manifiesto del host con la ruta real de {app}.
procedure WriteHostManifest();
var
  Json: string;
begin
  Json :=
    '{' + #13#10 +
    '  "name": "' + HostName + '",' + #13#10 +
    '  "description": "Agent Helper engine bridge",' + #13#10 +
    '  "path": "' + JsonPath(ExpandConstant('{app}\bin\agentd-host.exe')) + '",' + #13#10 +
    '  "type": "stdio",' + #13#10 +
    '  "allowed_origins": [' + OriginsJson() + ']' + #13#10 +
    '}' + #13#10;
  SaveStringToFile(ExpandConstant('{app}\' + HostName + '.json'), Json, False);
end;

// HostStarts comprueba que el puente arranca: si no lo hace aquí, tampoco lo
// haría desde Chrome y es mejor decirlo al instalar.
function HostStarts(): Boolean;
var
  Code: Integer;
begin
  Result := Exec(ExpandConstant('{app}\bin\agentd-host.exe'), '--version', '', SW_HIDE,
    ewWaitUntilTerminated, Code) and (Code = 0);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    WriteHostManifest();
    SaveStringToFile(ExpandConstant('{app}\VERSION'), '{#AppVersion}' + #13#10, False);
    if not HostStarts() then
    begin
      MsgBox(ExpandConstant('{cm:HostFailed}'), mbError, MB_OK);
      Abort();
    end;
  end;
end;

// DataDir es la carpeta de datos del motor: %LOCALAPPDATA%\agent-helper, o
// la que diga AGENT_HELPER_DIR (la misma regla que sigue el motor).
function DataDir(): string;
begin
  Result := GetEnv('AGENT_HELPER_DIR');
  if Result = '' then
    Result := ExpandConstant('{localappdata}\agent-helper');
end;

// DeleteData borra la carpeta de datos del motor y, solo si es la de
// siempre, los secretos del Administrador de credenciales (los del servicio
// "agent-helper"): con AGENT_HELPER_DIR el llavero sigue siendo el del
// usuario y no se toca.
procedure DeleteData();
var
  Code: Integer;
  Cmd: string;
begin
  DelTree(DataDir(), True, True, True);
  if GetEnv('AGENT_HELPER_DIR') <> '' then
    exit;
  Cmd := '(cmdkey /list) | Select-String ''agent-helper:'' | ForEach-Object {' +
    ' if ($_ -match ''(agent-helper:\S+)'') { cmdkey /delete:$($Matches[1]) | Out-Null } }';
  Exec(ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoLogo -NonInteractive -NoProfile -ExecutionPolicy Bypass -Command "' + Cmd + '"',
    '', SW_HIDE, ewWaitUntilTerminated, Code);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    StopEngine(ExpandConstant('{app}'));
    // La pregunta por defecto es No: los datos se conservan. Al desinstalar
    // en silencio no se pregunta; /DELETEDATA=1 los borra sin preguntar.
    if UninstallSilent() then
    begin
      if ExpandConstant('{param:DELETEDATA|0}') = '1' then
        DeleteData();
    end
    else if MsgBox(ExpandConstant('{cm:AskDeleteData}'), mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
      DeleteData();
  end;
end;
