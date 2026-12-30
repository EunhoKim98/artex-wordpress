[CmdletBinding()]
param(
    [string]$ArtexUrl = 'http://127.0.0.1:8787',
    [string]$EgoExecutable = '',
    [switch]$BuildOnly
)
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$tokenFile = Join-Path $repoRoot 'keys/ego-bridge.token'
$binary = Join-Path $repoRoot 'dist/artex-ego-bridge.exe'
New-Item -ItemType Directory -Path (Split-Path -Parent $binary) -Force | Out-Null

if (Get-Command go -ErrorAction SilentlyContinue) {
    Push-Location $repoRoot
    try {
        & go build -trimpath -o $binary ./cmd/artex-ego-bridge
        if ($LASTEXITCODE -ne 0) { throw 'Bridge build failed.' }
    } finally { Pop-Location }
} elseif (-not (Test-Path -LiteralPath $binary -PathType Leaf)) {
    throw 'Go 1.26.12 or newer is required to build the bridge. Build dist/artex-ego-bridge.exe before running this script.'
}
if ($BuildOnly) { Write-Output "Built $binary"; return }

New-Item -ItemType Directory -Path (Split-Path -Parent $tokenFile) -Force | Out-Null
if (-not (Test-Path -LiteralPath $tokenFile)) {
    $tokenBytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($tokenBytes) } finally { $rng.Dispose() }
    $token = -join ($tokenBytes | ForEach-Object { $_.ToString('x2') })
    # CreateNew prevents concurrent starts from rotating the panel's pairing key.
    $stream = [IO.File]::Open($tokenFile, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write)
    try {
        $encoded = [Text.Encoding]::ASCII.GetBytes($token)
        $stream.Write($encoded, 0, $encoded.Length)
    } finally { $stream.Dispose() }
    Write-Output 'Created the ignored pairing token file. Do not publish keys/.'
}
$bridgeArgs = @('-artex-url', $ArtexUrl, '-token-file', $tokenFile)
if ($EgoExecutable) { $bridgeArgs += @('-ego-executable', $EgoExecutable) }
# Foreground so Ctrl+C closes the bridge and its owned task browser.
& $binary @bridgeArgs
if ($LASTEXITCODE -ne 0) { throw "Ego bridge exited with code $LASTEXITCODE" }
