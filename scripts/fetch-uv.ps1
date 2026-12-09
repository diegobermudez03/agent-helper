# Deja uv.exe y uvx.exe (la versión fijada en kit/uv-release.txt) en una
# carpeta (TASK-031, ADR-0031, ADR-0052). Descarga de GitHub una sola vez a
# una caché y comprueba el sha256 del archivo antes de usarlo.
#
#   scripts\fetch-uv.ps1 <carpeta>                    # el de este equipo
#   scripts\fetch-uv.ps1 -Arch amd64|arm64 <carpeta>  # una arquitectura
#
# Escribe también <carpeta>\uv.version con la versión. No ejecuta uv.
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true, Position = 0)][string]$Out,
    [ValidateSet('amd64', 'arm64')][string]$Arch
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$release = Join-Path $root 'kit\uv-release.txt'

if (-not $Arch) {
    $Arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
}
$asset = if ($Arch -eq 'arm64') { 'aarch64-pc-windows-msvc.zip' } else { 'x86_64-pc-windows-msvc.zip' }

$lines = Get-Content -LiteralPath $release | Where-Object { $_ -notmatch '^\s*#' -and $_.Trim() }
$version = ($lines | Where-Object { $_ -match '^version\s' }) -split '\s+' | Select-Object -Last 1
$want = ($lines | Where-Object { $_ -match "^$([regex]::Escape($asset))\s" }) -split '\s+' | Select-Object -Last 1
if (-not $version -or -not $want) { throw "fetch-uv: $asset no está en $release" }

$cache = Join-Path $env:LOCALAPPDATA "agent-helper-dev\uv\$version"
New-Item -ItemType Directory -Force -Path $cache, $Out | Out-Null
$name = "uv-$asset"
$file = Join-Path $cache $name
if (-not (Test-Path -LiteralPath $file)) {
    $url = "https://github.com/astral-sh/uv/releases/download/$version/$name"
    $part = "$file.part"
    Invoke-WebRequest -Uri $url -OutFile $part -UseBasicParsing
    Move-Item -LiteralPath $part -Destination $file -Force
}
$got = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLower()
if ($got -ne $want) {
    Remove-Item -LiteralPath $file -Force
    throw "fetch-uv: el sha256 de $name no coincide (es $got)"
}

$tmp = Join-Path $cache 'x'
if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp -Recurse -Force }
Expand-Archive -LiteralPath $file -DestinationPath $tmp -Force
foreach ($exe in 'uv.exe', 'uvx.exe') {
    $src = Get-ChildItem -LiteralPath $tmp -Recurse -Filter $exe | Select-Object -First 1
    if (-not $src) { throw "fetch-uv: el archivo no trae $exe" }
    Copy-Item -LiteralPath $src.FullName -Destination (Join-Path $Out $exe) -Force
}
Remove-Item -LiteralPath $tmp -Recurse -Force
Set-Content -LiteralPath (Join-Path $Out 'uv.version') -Value $version -Encoding ascii -NoNewline
Write-Output "uv $version ($Arch) en $Out"
