# Arma el instalador de Windows (TASK-046, ADR-0047, ADR-0052) con Inno Setup,
# sin firma comercial.
#
#   scripts\build-windows-setup.ps1 [-Arch amd64|arm64] [-Version <versión>]
#                                   [-ExtensionId <id>]... [-Out <carpeta>]
#
# Deja <carpeta>\agent-helper-windows-<arch>-setup.exe (por defecto en dist\),
# el nombre que enlaza el asistente de la extensión (TASK-081). Se instala solo
# para el usuario, en %LOCALAPPDATA%\Programs\AgentHelper:
#   bin\         agentd.exe, agentd-host.exe, uv.exe, uvx.exe
#   licenses\    licencias de lo que se distribuye (uv)
#   THIRD_PARTY_NOTICES.txt, VERSION y el manifiesto del host
# y registra el host para Google Chrome en HKCU.
#
# Sin -ExtensionId se autoriza solo la extensión de desarrollo (id fijo por su
# "key") y la versión lleva "-dev". El instalador público pasa el id de la
# Chrome Web Store (TASK-084).
[CmdletBinding()]
param(
    [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
    [string]$Version,
    [string[]]$ExtensionId,
    [string]$Out
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$devExtensionId = 'hnpdfckddgpkleccllneojefccdpmefn'
if (-not $Out) { $Out = Join-Path $root 'dist' }

$dev = $false
if (-not $ExtensionId) {
    $ExtensionId = @($devExtensionId)
    $dev = $true
}
foreach ($id in $ExtensionId) {
    if ($id -notmatch '^[a-p]{32}$') { throw "id de extensión inválido: $id" }
}
$ids = $ExtensionId -join ','

if (-not $Version) {
    $describe = (& git -C $root describe --always --dirty 2>$null)
    if (-not $describe) { $describe = 'local' }
    $Version = "0.1.0-setup.$describe"
}
if ($dev -and $Version -notlike '*-dev*') { $Version = "$Version-dev" }
if ($Version -notmatch '^[0-9A-Za-z.+-]+$') { throw "versión inválida: $Version" }

$iscc = (Get-Command 'iscc.exe' -ErrorAction SilentlyContinue).Source
if (-not $iscc) {
    foreach ($p in "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe", "$env:ProgramFiles\Inno Setup 6\ISCC.exe") {
        if (Test-Path -LiteralPath $p) { $iscc = $p; break }
    }
}
if (-not $iscc) { throw 'falta Inno Setup 6 (ISCC.exe); instálalo con: winget install JRSoftware.InnoSetup' }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("ah-setup-" + [guid]::NewGuid().ToString('N').Substring(0, 8))
$bin = Join-Path $tmp 'bin'
New-Item -ItemType Directory -Force -Path $bin | Out-Null
try {
    # Motor y puente, sin cgo (SQLite es Go puro).
    $extVersion = (Select-String -LiteralPath (Join-Path $root 'extension\agent-helper\manifest.json') `
            -Pattern '^\s*"version":\s*"([^"]*)"' | Select-Object -First 1).Matches[0].Groups[1].Value
    $pkg = 'github.com/diegobermudez03/agent-helper/engine/internal/version'
    Push-Location (Join-Path $root 'engine')
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = $Arch
    & go build -trimpath -ldflags "-s -w -X $pkg.Engine=$Version -X $pkg.Extension=$extVersion" -o "$bin\" ./cmd/agentd ./cmd/agentd-host
    $ok = $LASTEXITCODE -eq 0
    Remove-Item Env:GOOS, Env:GOARCH
    Pop-Location
    if (-not $ok) { throw 'la compilación del motor falló' }

    & (Join-Path $PSScriptRoot 'fetch-uv.ps1') -Arch $Arch $bin | Out-Null
    Remove-Item -LiteralPath (Join-Path $bin 'uv.version') -Force -ErrorAction SilentlyContinue

    # Avisos de terceros (TASK-083): se comprueba que estén al día.
    & node (Join-Path $PSScriptRoot 'third-party-notices.mjs') --check | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'THIRD_PARTY_NOTICES.txt no está al día (scripts/third-party-notices.mjs)' }

    New-Item -ItemType Directory -Force -Path $Out | Out-Null
    $base = "agent-helper-windows-$Arch-setup"
    $targetArch = if ($Arch -eq 'arm64') { 'arm64' } else { 'x64compatible' }
    & $iscc `
        "/DAppVersion=$Version" `
        "/DSourceBin=$bin" `
        "/DSourceRoot=$root" `
        "/DExtensionIds=$ids" `
        "/DOutputDir=$Out" `
        "/DOutputBase=$base" `
        "/DTargetArch=$targetArch" `
        (Join-Path $root 'installer\windows\agent-helper.iss') | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Inno Setup falló' }
    Write-Output "instalador: $(Join-Path $Out "$base.exe") ($Version)"
}
finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
