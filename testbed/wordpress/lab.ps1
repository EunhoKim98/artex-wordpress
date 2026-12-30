[CmdletBinding()]
param(
    [Parameter(Position = 0)]
    [ValidateSet('start', 'stop', 'status', 'plugin-install', 'plugin-delete', 'wp', 'snapshot', 'restore', 'reset', 'manifest', 'scope', 'connect', 'verify', 'logs')]
    [string]$Action = 'status',
    [string]$Plugin,
    [string]$Version,
    [switch]$Activate,
    [long]$TaskId = 0,
    [string]$ArtexProject = 'artex',
    [string]$Name = 'baseline',
    [string[]]$WpArgs = @()
)

$ErrorActionPreference = 'Stop'
$LabDir = [IO.Path]::GetFullPath($PSScriptRoot)
$RepoDir = [IO.Path]::GetFullPath((Join-Path $LabDir '../..'))
$EnvPath = Join-Path $LabDir '.env'
$AccessPath = Join-Path $RepoDir 'keys/wordpress-lab-access.json'
$Project = 'artex-wp-lab'
$ComposeArgs = @('compose', '--project-name', $Project, '--env-file', $EnvPath, '--file', (Join-Path $LabDir 'compose.yml'))
$Utf8 = New-Object Text.UTF8Encoding($false)

function Write-Utf8([string]$Path, [string]$Text) {
    [IO.File]::WriteAllText($Path, $Text, $Utf8)
}

function New-LabPassword {
    $bytes = New-Object byte[] 24
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    return [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
}

function Read-LabEnv {
    $values = @{}
    foreach ($line in [IO.File]::ReadAllLines($EnvPath)) {
        if ($line -match '^([A-Z_][A-Z0-9_]*)=(.*)$') { $values[$matches[1]] = $matches[2] }
    }
    return $values
}

function Initialize-Lab {
    foreach ($dir in @('packages', 'backups', 'runtime')) {
        [IO.Directory]::CreateDirectory((Join-Path $LabDir $dir)) | Out-Null
    }
    [IO.Directory]::CreateDirectory((Split-Path $AccessPath)) | Out-Null
    if (!(Test-Path -LiteralPath $EnvPath)) {
        $values = [ordered]@{
            WP_LAB_PORT = '8880'
            WP_LAB_MAIL_PORT = '8025'
            LAB_DB_ROOT_PASSWORD = New-LabPassword
            LAB_DB_PASSWORD = New-LabPassword
            LAB_ADMIN_USER = 'artex_admin'
            LAB_ADMIN_PASSWORD = New-LabPassword
            LAB_EDITOR_PASSWORD = New-LabPassword
            LAB_AUTHOR_PASSWORD = New-LabPassword
            LAB_CONTRIBUTOR_PASSWORD = New-LabPassword
            LAB_SUBSCRIBER_PASSWORD = New-LabPassword
        }
        $lines = @('# Private local testbed settings; do not commit.')
        foreach ($key in $values.Keys) { $lines += "$key=$($values[$key])" }
        Write-Utf8 $EnvPath (($lines -join "`n") + "`n")
    }
    $cfg = Read-LabEnv
    foreach ($key in @('WP_LAB_PORT', 'WP_LAB_MAIL_PORT')) {
        $port = 0
        if (![int]::TryParse($cfg[$key], [ref]$port) -or $port -lt 1024 -or $port -gt 65535) {
            throw "$key must be a port from 1024 to 65535 in $EnvPath"
        }
    }
    $accounts = @([ordered]@{ username = $cfg.LAB_ADMIN_USER; role = 'administrator'; password = $cfg.LAB_ADMIN_PASSWORD })
    foreach ($role in @('editor', 'author', 'contributor', 'subscriber')) {
        $password = $cfg['LAB_' + $role.ToUpperInvariant() + '_PASSWORD']
        if (!$password) { throw "Missing password for lab_$role in $EnvPath" }
        $accounts += [ordered]@{ username = "lab_$role"; role = $role; password = $password }
    }
    $access = [ordered]@{
        site_url = "http://127.0.0.1:$($cfg.WP_LAB_PORT)"
        admin_url = "http://127.0.0.1:$($cfg.WP_LAB_PORT)/wp-admin/"
        artex_target_url = "http://host.docker.internal:$($cfg.WP_LAB_PORT)"
        mail_url = "http://127.0.0.1:$($cfg.WP_LAB_MAIL_PORT)"
        accounts = $accounts
    }
    Write-Utf8 $AccessPath (($access | ConvertTo-Json -Depth 5) + "`n")
}

function Invoke-LabCompose([string[]]$Arguments) {
    & docker @ComposeArgs @Arguments
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose failed (exit $LASTEXITCODE)." }
}

function Invoke-Wp([string[]]$Arguments) {
    Invoke-LabCompose (@('run', '--rm', '-T', '--no-deps', 'cli', '--skip-plugins', '--skip-themes') + $Arguments)
}

function Show-AccessLocation {
    $cfg = Read-LabEnv
    Write-Host "WordPress: http://127.0.0.1:$($cfg.WP_LAB_PORT)/wp-admin/"
    Write-Host "ARTEX container target: http://host.docker.internal:$($cfg.WP_LAB_PORT)"
    Write-Host "Mail inbox: http://127.0.0.1:$($cfg.WP_LAB_MAIL_PORT)"
    Write-Host "Private role credentials: $AccessPath"
}

function Start-Lab {
    Invoke-LabCompose -Arguments @('up', '-d', '--wait', '--wait-timeout', '180', 'db', 'mailpit', 'wordpress')
    Invoke-LabCompose -Arguments @('run', '--rm', '-T', '--no-deps', '--entrypoint', 'sh', 'cli', '/lab/bootstrap.sh')
    Show-AccessLocation
}

function Write-ArtexScope {
    $cfg = Read-LabEnv
    $resolve = "echo gethostbyname('host.docker.internal');"
    $ip = (@(Invoke-LabCompose -Arguments @('run', '--rm', '-T', '--no-deps', '--entrypoint', 'php', 'cli', '-r', $resolve)) -join '').Trim()
    $address = $null
    if (![Net.IPAddress]::TryParse($ip, [ref]$address) -or $address.AddressFamily -ne [Net.Sockets.AddressFamily]::InterNetwork) {
        throw 'Could not resolve the Docker host IPv4 address.'
    }
    $port = [int]$cfg.WP_LAB_PORT
    $scope = [ordered]@{
        target_url = "http://host.docker.internal:$port/"
        task_scope = @(
            [ordered]@{ kind = 'exact_host'; value = 'host.docker.internal'; port = $port; reason = 'Owned local WordPress plugin testbed' },
            [ordered]@{ kind = 'ip'; value = $ip; port = $port; reason = 'Owned local WordPress plugin testbed; one host and one port' }
        )
        scope_domains = @("=host.docker.internal:$port")
        scope_cidrs = @("${ip}/32:$port")
    }
    $json = $scope | ConvertTo-Json -Depth 5
    Write-Utf8 (Join-Path $LabDir 'runtime/artex-scope.json') ($json + "`n")
    $json
}

function Get-ArtexScope {
    Write-ArtexScope | Out-Null
    return Get-Content -Raw -LiteralPath (Join-Path $LabDir 'runtime/artex-scope.json') | ConvertFrom-Json
}

function Get-ArtexBrowserPinReady($Base, $Headers, $Scope) {
    $target = [Uri]$Scope.target_url
    $addresses = @($Scope.scope_cidrs | ForEach-Object { $_ -replace '/32:\d+$', '' })
    $response = Invoke-RestMethod -Uri "$Base/api/tasks/$TaskId/target-pins" -Headers $Headers
    foreach ($pin in $response.pins) {
        if ($pin.status -eq 'active' -and $pin.host -eq $target.Host -and $pin.port -eq $target.Port) {
            foreach ($ip in $pin.pinned_ips) { if ($ip -in $addresses) { return $true } }
        }
    }
    return $false
}

function Connect-ArtexTask {
    if ($TaskId -le 0) { throw 'Supply -TaskId with the ARTEX task to connect to this lab.' }
    $scope = Get-ArtexScope
    $adminPath = Join-Path $RepoDir 'keys/admin-access.json'
    if (!(Test-Path -LiteralPath $adminPath -PathType Leaf)) {
        throw "Store the local ARTEX administrator's url, username and password in $adminPath, or add runtime/artex-scope.json's task_scope entries through the ARTEX UI."
    }
    $admin = Get-Content -Raw -LiteralPath $adminPath | ConvertFrom-Json
    $base = ([string]$admin.url).TrimEnd('/')
    $origin = $null
    if (![Uri]::TryCreate($base, [UriKind]::Absolute, [ref]$origin) -or $origin.Scheme -ne 'http' -or $origin.Host -notin @('127.0.0.1', 'localhost') -or $origin.AbsolutePath -ne '/') {
        throw 'The automatic connection command requires a local ARTEX URL in keys/admin-access.json.'
    }
    $loginBody = @{ username = $admin.username; password = $admin.password } | ConvertTo-Json -Compress
    $login = Invoke-RestMethod -Method Post -Uri "$base/api/auth/login" -ContentType 'application/json' -Body $loginBody
    if (!$login.token) { throw 'ARTEX sign-in did not return a session.' }
    $headers = @{ Authorization = "Bearer $($login.token)" }
    # Confirm that the task exists before modifying either scope entry.
    Invoke-RestMethod -Uri "$base/api/tasks/$TaskId/egress" -Headers $headers | Out-Null
    foreach ($entry in $scope.task_scope) {
        Invoke-RestMethod -Method Post -Uri "$base/api/tasks/$TaskId/scope" -Headers $headers -ContentType 'application/json' -Body ($entry | ConvertTo-Json -Compress) | Out-Null
    }
    $actual = Invoke-RestMethod -Uri "$base/api/tasks/$TaskId/egress" -Headers $headers
    foreach ($value in $scope.scope_domains) { if ($value -notin $actual.domains) { throw 'ARTEX did not confirm the lab domain scope.' } }
    foreach ($value in $scope.scope_cidrs) { if ($value -notin $actual.cidrs) { throw 'ARTEX did not confirm the lab IP scope.' } }
    $pinReady = Get-ArtexBrowserPinReady $base $headers $scope
    if (!$pinReady) {
        Write-Warning "Network scope is registered, but the browser target pin is missing, revoked, or stale. In Function > Browser, start Task ID $TaskId and navigate to $($scope.target_url). Approve only this lab host and port at $base/system/intercept/approvals/, then reload and run connect again."
    }
    $result = [ordered]@{ task_id = $TaskId; artex_url = $base; target_url = $scope.target_url; scope_registered = $true; browser_pin_ready = $pinReady }
    $json = $result | ConvertTo-Json
    Write-Utf8 (Join-Path $LabDir 'runtime/artex-connection.json') ($json + "`n")
    $json
}

function Test-ArtexConnection {
    $scope = Get-ArtexScope
    $ids = @(& docker ps --filter "label=com.docker.compose.project=$ArtexProject" --filter 'label=com.docker.compose.service=artex' --format '{{.ID}}')
    if ($LASTEXITCODE -ne 0 -or $ids.Count -ne 1) { throw "Expected one running ARTEX panel in Compose project $ArtexProject." }
    $reverse = '$ctx = stream_context_create(array(''http'' => array(''timeout'' => 10))); $body = file_get_contents(''http://host.docker.internal:8787/api/auth/status'', false, $ctx); if ($body === false) { exit(1); } $status = json_decode($body, true); if (!is_array($status) || !array_key_exists(''initialized'', $status)) { exit(1); } echo ''wordpress_to_artex_ok'', PHP_EOL;'
    Invoke-LabCompose -Arguments @('exec', '-T', 'wordpress', 'php', '-r', $reverse)
    $encoded = [Convert]::ToBase64String($Utf8.GetBytes(($scope | ConvertTo-Json -Depth 5 -Compress)))
    Get-Content -Raw -LiteralPath (Join-Path $LabDir 'verify.py') | & docker exec -i $ids[0] python3 - $encoded
    if ($LASTEXITCODE -ne 0) { throw 'ARTEX to WordPress integration verification failed.' }
}

function Assert-LabOwnership {
    # Fixed project and explicit volume labels keep reset away from ARTEX data.
    foreach ($suffix in @('db_data', 'wp_data', 'mail_data')) {
        $volume = "${Project}_$suffix"
        $exists = & docker volume ls --filter "name=^${volume}$" --format '{{.Name}}'
        if ($LASTEXITCODE -ne 0) { throw 'Cannot inspect Docker volumes.' }
        if ($exists) {
            $metadata = & docker volume inspect $volume | ConvertFrom-Json
            $owner = $metadata[0].Labels.'com.docker.compose.project'
            if ($LASTEXITCODE -ne 0 -or $owner -ne $Project) { throw "Refusing to remove a volume outside $Project" }
        }
    }
}

function Clear-Lab {
    Assert-LabOwnership
    Write-Host "Resetting only $Project containers and named volumes. Packages and snapshots are retained."
    Invoke-LabCompose -Arguments @('down', '--volumes', '--remove-orphans')
}

function Assert-SnapshotName {
    if ($Name -notmatch '^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$') { throw 'Snapshot name must contain 1-64 letters, digits, underscores or hyphens.' }
}

function Get-LabManifest {
    $core = (@(Invoke-Wp -Arguments @('core', 'version')) -join "`n").Trim()
    $pluginData = (@(Invoke-Wp -Arguments @('plugin', 'list', '--skip-update-check', '--format=json')) -join "`n") | ConvertFrom-Json
    $themeData = (@(Invoke-Wp -Arguments @('theme', 'list', '--skip-update-check', '--format=json')) -join "`n") | ConvertFrom-Json
    $plugins = @($pluginData | Select-Object name, status, version, auto_update)
    $themes = @($themeData | Select-Object name, status, version, auto_update)
    $ids = @(& docker ps -a --filter "label=com.docker.compose.project=$Project" --format '{{.ID}}')
    if ($LASTEXITCODE -ne 0) { throw 'Cannot inspect lab containers.' }
    $images = @(foreach ($id in $ids) {
        $metadata = & docker inspect $id | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0) { throw 'Cannot inspect lab image identity.' }
        [ordered]@{ container = $metadata[0].Name.TrimStart('/'); image = $metadata[0].Config.Image; image_id = $metadata[0].Image }
    })
    return [ordered]@{ recorded_at = (Get-Date).ToUniversalTime().ToString('o'); core = $core; images = $images; plugins = $plugins; themes = $themes }
}

function Save-Snapshot {
    Assert-SnapshotName
    $dest = Join-Path $LabDir "backups/$Name"
    if (Test-Path -LiteralPath (Join-Path $dest 'COMPLETE')) { throw "Snapshot already exists: $Name. Choose a new -Name." }
    [IO.Directory]::CreateDirectory($dest) | Out-Null
    Invoke-LabCompose -Arguments @('stop', 'wordpress')
    try {
        Invoke-Wp -Arguments @('db', 'export', "/backups/$Name/database.sql", '--add-drop-table')
        $archive = "tar --exclude='./wp-content/mu-plugins/artex-lab.php' -czf /backups/$Name/wordpress.tar.gz -C /var/www/html ."
        Invoke-LabCompose -Arguments @('run', '--rm', '-T', '--no-deps', '--user', '0:0', '--entrypoint', 'sh', 'cli', '-c', $archive)
        $manifest = Get-LabManifest
        Write-Utf8 (Join-Path $dest 'manifest.json') (($manifest | ConvertTo-Json -Depth 10) + "`n")
        Write-Utf8 (Join-Path $dest 'COMPLETE') "Snapshot ready`n"
        Write-Host "Saved snapshot: $dest"
    } finally {
        Invoke-LabCompose -Arguments @('up', '-d', '--wait', '--wait-timeout', '120', 'wordpress')
    }
}

Initialize-Lab
switch ($Action) {
    'start' {
        Start-Lab
        Write-ArtexScope
        if (!(Test-Path -LiteralPath (Join-Path $LabDir 'backups/baseline/COMPLETE'))) { $Name = 'baseline'; Save-Snapshot }
    }
    'stop' { Invoke-LabCompose -Arguments @('stop') }
    'status' { Invoke-LabCompose -Arguments @('ps'); Show-AccessLocation }
    'logs' { Invoke-LabCompose -Arguments @('logs', '--tail', '100', 'wordpress') }
    'wp' {
        if (!$WpArgs.Count) { throw 'Supply -WpArgs, for example @("plugin", "list").' }
        Invoke-Wp -Arguments $WpArgs
    }
    'plugin-install' {
        if (!$Plugin) { throw 'Supply -Plugin with a WordPress.org slug, ZIP path, or HTTP(S) ZIP URL.' }
        $target = $Plugin
        if (Test-Path -LiteralPath $Plugin -PathType Leaf) {
            $source = (Resolve-Path -LiteralPath $Plugin).Path
            if ([IO.Path]::GetExtension($source) -ne '.zip') { throw 'Local plugin packages must be ZIP files.' }
            $filename = [IO.Path]::GetFileName($source)
            $dest = Join-Path $LabDir "packages/$filename"
            if ([IO.Path]::GetFullPath($source) -ne [IO.Path]::GetFullPath($dest)) { Copy-Item -LiteralPath $source -Destination $dest -Force }
            $target = "/packages/$filename"
        } elseif ($Plugin -notmatch '^https?://' -and $Plugin -notmatch '^[a-z0-9][a-z0-9-]*$') {
            throw 'Invalid plugin slug or missing local ZIP.'
        }
        $install = @('plugin', 'install', $target, '--force')
        if ($Version) {
            if ($Version -notmatch '^[A-Za-z0-9][A-Za-z0-9._-]*$') { throw 'Invalid version.' }
            $install += "--version=$Version"
        }
        if ($Activate) { $install += '--activate' }
        Invoke-Wp -Arguments $install
    }
    'plugin-delete' {
        if ($Plugin -notmatch '^[a-z0-9][a-z0-9-]*$') { throw 'Supply -Plugin with the installed plugin slug.' }
        Invoke-Wp -Arguments @('plugin', 'deactivate', $Plugin)
        Invoke-Wp -Arguments @('plugin', 'delete', $Plugin)
    }
    'snapshot' { Save-Snapshot }
    'restore' {
        Assert-SnapshotName
        $source = Join-Path $LabDir "backups/$Name"
        foreach ($file in @('COMPLETE', 'database.sql', 'wordpress.tar.gz', 'manifest.json')) {
            if (!(Test-Path -LiteralPath (Join-Path $source $file) -PathType Leaf)) { throw "Incomplete snapshot: $Name" }
        }
        Clear-Lab
        Invoke-LabCompose -Arguments @('up', '-d', '--wait', '--wait-timeout', '180', 'db', 'mailpit')
        $unpack = "tar -xzpf /backups/$Name/wordpress.tar.gz -C /var/www/html"
        Invoke-LabCompose -Arguments @('run', '--rm', '-T', '--no-deps', '--user', '0:0', '--entrypoint', 'sh', 'cli', '-c', $unpack)
        Invoke-Wp -Arguments @('db', 'import', "/backups/$Name/database.sql")
        Invoke-LabCompose -Arguments @('up', '-d', '--wait', '--wait-timeout', '180', 'wordpress')
        Show-AccessLocation
    }
    'reset' { Clear-Lab; Start-Lab; Write-ArtexScope }
    'scope' { Write-ArtexScope }
    'connect' { Connect-ArtexTask }
    'verify' { Test-ArtexConnection }
    'manifest' {
        $manifest = Get-LabManifest
        $json = $manifest | ConvertTo-Json -Depth 10
        Write-Utf8 (Join-Path $LabDir 'runtime/manifest.json') ($json + "`n")
        $json
    }
}
