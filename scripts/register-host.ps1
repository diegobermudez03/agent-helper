# Registra el host de Native Messaging de Agent Helper para desarrollo
# (Windows; el equivalente de scripts/register-host.sh en macOS, ADR-0052).
#
# Compila agentd.exe y agentd-host.exe juntos (el host lanza el agentd que
# está a su lado) fuera del repositorio, en %LOCALAPPDATA%\agent-helper-dev\bin.
# Escribe el manifiesto del host ahí mismo y apunta a él desde el registro,
# que es donde Chrome busca los hosts en Windows:
# HKCU\Software\Google\Chrome\NativeMessagingHosts\<nombre>.
#
# Uso:
#   scripts\register-host.ps1 [-EngineDir <dir del motor>]
#                             [-BinDir <carpeta de los binarios>]
#                             [-ExtensionId <id>]...
#                             [-Picker <comando>] [-Opener <comando>]
#                             [-NoUv]
#   scripts\register-host.ps1 -Unregister
#
# Sin -ExtensionId se autorizan las dos extensiones de desarrollo:
# extension/agent-helper y extension/host-test (ids fijos por su "key").
# Con -EngineDir el manifiesto apunta a un envoltorio .cmd que fija
# AGENT_HELPER_DIR (y AGENTD_KEYRING=memory, AGENTD_TRASH=off, AGENTD_UV=off,
# AGENTD_NODE=off) para no tocar el motor, la base, el llavero ni la papelera
# reales. -Picker fija AGENT_HELPER_PICKER (el host usa ese comando en lugar
# del diálogo de carpetas del sistema) y -Opener fija AGENT_HELPER_OPENER
# (el comando que abre los archivos de una tarea, host.open_path).
#
# Junto a los binarios deja uv.exe y uvx.exe (kit/uv-release.txt, con
# scripts/fetch-uv.ps1): el motor prepara con ellos el Python incluido en su
# carpeta de datos la primera vez (descarga ~70 MB). Con -NoUv no se descarga.
#
# Cada registro compila una versión distinta (0.1.0-dev+<commit>.<fecha>) y,
# al final, cierra el host y el motor que usen estos binarios: el siguiente
# contacto de la extensión lanza los nuevos.
[CmdletBinding()]
param(
    [string]$EngineDir,
    [string]$BinDir,
    [string[]]$ExtensionId,
    [string]$Picker,
    [string]$Opener,
    [switch]$NoUv,
    [switch]$Unregister
)

$ErrorActionPreference = 'Stop'
$NAME = 'io.github.diegobermudez03.agent_helper'
$TEST_EXTENSION_ID = 'pjblliehkdopjgodmphmpkmchkofknmd'
$APP_EXTENSION_ID = 'hnpdfckddgpkleccllneojefccdpmefn'
$root = Split-Path -Parent $PSScriptRoot
if (-not $BinDir) { $BinDir = Join-Path $env:LOCALAPPDATA 'agent-helper-dev\bin' }
$regKey = 'HKCU:\Software\Google\Chrome\NativeMessagingHosts\' + $NAME
$manifest = Join-Path $BinDir "$NAME.json"

if ($Unregister) {
    if (Test-Path -LiteralPath $regKey) { Remove-Item -LiteralPath $regKey -Force }
    if (Test-Path -LiteralPath $manifest) { Remove-Item -LiteralPath $manifest -Force }
    Write-Output "quitado $regKey"
    return
}

if (-not $ExtensionId) { $ExtensionId = @($APP_EXTENSION_ID, $TEST_EXTENSION_ID) }
foreach ($id in $ExtensionId) {
    if ($id -notmatch '^[a-p]{32}$') { throw "id de extensión inválido: $id" }
}

New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
$commit = (& git -C $root rev-parse --short HEAD 2>$null)
if (-not $commit) { $commit = 'local' }
$version = "0.1.0-dev+$commit." + (Get-Date).ToUniversalTime().ToString('yyyyMMddHHmmss')
$extVersion = (Select-String -LiteralPath (Join-Path $root 'extension\agent-helper\manifest.json') `
        -Pattern '^\s*"version":\s*"([^"]*)"' | Select-Object -First 1).Matches[0].Groups[1].Value
$pkg = 'github.com/diegobermudez03/agent-helper/engine/internal/version'

# Se compila aparte y se mueve al final: Windows no deja reemplazar un
# ejecutable en marcha, pero sí apartarlo (ADR-0052).
$build = Join-Path ([IO.Path]::GetTempPath()) ("ah-build-" + [guid]::NewGuid().ToString('N').Substring(0, 8))
New-Item -ItemType Directory -Force -Path $build | Out-Null
try {
    Push-Location (Join-Path $root 'engine')
    $env:CGO_ENABLED = '0'
    & go build -ldflags "-X $pkg.Engine=$version -X $pkg.Extension=$extVersion" -o "$build\" ./cmd/agentd ./cmd/agentd-host
    if ($LASTEXITCODE -ne 0) { throw 'la compilación falló' }
    Pop-Location
    foreach ($exe in 'agentd.exe', 'agentd-host.exe') {
        $dst = Join-Path $BinDir $exe
        if (Test-Path -LiteralPath $dst) {
            $old = "$dst.old"
            if (Test-Path -LiteralPath $old) { Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue }
            Move-Item -LiteralPath $dst -Destination $old -Force
        }
        Move-Item -LiteralPath (Join-Path $build $exe) -Destination $dst -Force
    }
}
finally {
    Remove-Item -LiteralPath $build -Recurse -Force -ErrorAction SilentlyContinue
}

# Un motor de prueba no usa el uv instalado: no hace falta descargarlo.
if (-not $NoUv -and -not $EngineDir) {
    $wantUv = ((Get-Content -LiteralPath (Join-Path $root 'kit\uv-release.txt') |
            Where-Object { $_ -match '^version\s' }) -split '\s+' | Select-Object -Last 1)
    $haveUv = ''
    $uvVersionFile = Join-Path $BinDir 'uv.version'
    if (Test-Path -LiteralPath $uvVersionFile) { $haveUv = (Get-Content -LiteralPath $uvVersionFile -Raw).Trim() }
    if ($haveUv -ne $wantUv) {
        try { & (Join-Path $PSScriptRoot 'fetch-uv.ps1') $BinDir }
        catch { Write-Warning "no se pudo descargar uv $wantUv; el motor corre sin el Python incluido: $_" }
    }
}

$hostPath = Join-Path $BinDir 'agentd-host.exe'
if ($EngineDir -or $Picker -or $Opener) {
    # El nombre del envoltorio lleva un resumen de sus variables para que dos
    # registros de prueba no se pisen.
    $sha = [Security.Cryptography.SHA1]::Create()
    $tag = ([BitConverter]::ToString($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes("$EngineDir`n$Picker`n$Opener"))) -replace '-', '').Substring(0, 8).ToLower()
    $hostPath = Join-Path $BinDir "agentd-host-$tag.cmd"
    $lines = @('@echo off')
    if ($EngineDir) {
        # Un motor de prueba guarda los secretos de MCP en memoria (nunca en
        # el llavero real), no usa la papelera del sistema ni descarga el
        # Python y el Node incluidos.
        $lines += "set ""AGENT_HELPER_DIR=$EngineDir"""
        $lines += 'set "AGENTD_KEYRING=memory"'
        $lines += 'set "AGENTD_TRASH=off"'
        $lines += 'if not defined AGENTD_UV set "AGENTD_UV=off"'
        $lines += 'if not defined AGENTD_NODE set "AGENTD_NODE=off"'
    }
    if ($Picker) { $lines += "set ""AGENT_HELPER_PICKER=$Picker""" }
    if ($Opener) { $lines += "set ""AGENT_HELPER_OPENER=$Opener""" }
    $lines += "`"$BinDir\agentd-host.exe`" %*"
    Set-Content -LiteralPath $hostPath -Value ($lines -join "`r`n") -Encoding ascii
}

$origins = @($ExtensionId | ForEach-Object { "chrome-extension://$_/" })
$json = [ordered]@{
    name            = $NAME
    description     = 'Agent Helper engine bridge'
    path            = $hostPath
    type            = 'stdio'
    allowed_origins = $origins
} | ConvertTo-Json
# Sin marca de orden de bytes: Chrome no la espera en el manifiesto.
[IO.File]::WriteAllText($manifest, $json, (New-Object Text.UTF8Encoding $false))

New-Item -Path $regKey -Force | Out-Null
Set-ItemProperty -LiteralPath $regKey -Name '(default)' -Value $manifest
Write-Output "registrado $regKey -> $manifest -> $hostPath (motor $version, extensión $extVersion)"

# El host y el motor que corrían con los binarios anteriores se cierran (sus
# tareas siguen en la base y se reanudan); el host lanza el motor nuevo
# cuando Chrome lo necesite.
Get-CimInstance Win32_Process -Filter "Name='agentd-host.exe' OR Name='agentd.exe'" | ForEach-Object {
    $line = $_.CommandLine
    if (-not $line) { return }
    $mine = $line -like "*$BinDir*"
    if ($EngineDir) { $mine = $mine -or ($line -like "*$EngineDir*") }
    if ($mine) { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
}
