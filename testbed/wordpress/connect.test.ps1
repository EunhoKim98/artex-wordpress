$ErrorActionPreference = 'Stop'
# Load only the connection function; do not start or alter Docker resources.
$ast = [Management.Automation.Language.Parser]::ParseFile((Join-Path $PSScriptRoot 'lab.ps1'), [ref]$null, [ref]$null)
foreach ($name in @('Get-ArtexBrowserPinReady', 'Connect-ArtexTask')) {
    $definition = $ast.Find({ param($node) $node -is [Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name }, $true)
    if ($definition) { Invoke-Expression $definition.Extent.Text }
}
$RepoDir = Join-Path ([IO.Path]::GetTempPath()) ('artex-connect-test-' + [guid]::NewGuid().ToString('N'))
$LabDir = $RepoDir
$TaskId = 12
$script:TestPins = @()
New-Item -ItemType Directory -Path (Join-Path $RepoDir 'keys'), (Join-Path $LabDir 'runtime') -Force | Out-Null
[IO.File]::WriteAllText((Join-Path $RepoDir 'keys/admin-access.json'), '{"url":"http://127.0.0.1:8787","username":"fixture","password":"fixture"}')
function Write-Utf8($Path, $Text) { [IO.File]::WriteAllText($Path, $Text) }
function Get-ArtexScope {
    return [pscustomobject]@{
        target_url = 'http://host.docker.internal:8880/'
        task_scope = @(@{kind='exact_host'; value='host.docker.internal'; port=8880}, @{kind='ip'; value='192.168.65.254'; port=8880})
        scope_domains = @('=host.docker.internal:8880')
        scope_cidrs = @('192.168.65.254/32:8880')
    }
}
function Invoke-RestMethod($Method = 'Get', $Uri, $Headers, $ContentType, $Body) {
    switch -Regex ($Uri) {
        '/api/auth/login$' { return @{token='fixture-session'} }
        '/api/tasks/12/egress$' { return @{domains=@('=host.docker.internal:8880'); cidrs=@('192.168.65.254/32:8880')} }
        '/api/tasks/12/scope$' { return @{ok=$true} }
        '/api/tasks/12/target-pins$' { return @{pins=$script:TestPins} }
        default { throw "Unexpected network action: $Method $Uri" }
    }
}
try {
    foreach ($case in @(
        @{name='missing pin'; status=''; port=8880; ip='192.168.65.254'; ready=$false},
        @{name='active pin'; status='active'; port=8880; ip='192.168.65.254'; ready=$true},
        @{name='revoked pin'; status='revoked'; port=8880; ip='192.168.65.254'; ready=$false},
        @{name='wrong port'; status='active'; port=8787; ip='192.168.65.254'; ready=$false},
        @{name='stale address'; status='active'; port=8880; ip='192.168.65.253'; ready=$false}
    )) {
        $script:TestPins = @()
        if ($case.status) { $script:TestPins = @(@{host='host.docker.internal'; port=$case.port; status=$case.status; pinned_ips=@($case.ip)}) }
        $result = Connect-ArtexTask -WarningAction SilentlyContinue | ConvertFrom-Json
        if ($result.browser_pin_ready -ne $case.ready) { throw "$($case.name): expected browser_pin_ready=$($case.ready), got '$($result.browser_pin_ready)'" }
        if (!$result.scope_registered) { throw 'Scope registration was lost.' }
        Write-Host "PASS $($case.name)"
    }
} finally {
    $resolved = [IO.Path]::GetFullPath($RepoDir)
    $expected = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\') + '\artex-connect-test-'
    if ($resolved.StartsWith($expected, [StringComparison]::OrdinalIgnoreCase)) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
