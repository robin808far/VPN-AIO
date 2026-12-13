param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('red', 'green', 'green-round2', 'vet')]
    [string] $Phase
)

$ErrorActionPreference = 'Stop'
$moduleRoot = [System.IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../../../..'))
$statusTemp = 'C:\Users\mef\AppData\Local\Temp\opencode\smartdns-p0a-portability-20261213\status'
$environment = [ordered]@{
    GOWORK = 'off'
    GOTOOLCHAIN = 'local'
    GOPROXY = 'off'
    GOSUMDB = 'off'
    GOVCS = '*:off'
    GOENV = 'off'
    GOFLAGS = ''
    CGO_ENABLED = '0'
    GOOS = 'windows'
    GOARCH = 'amd64'
    GOMODCACHE = 'C:\Users\mef\go\pkg\mod'
    GOCACHE = (Join-Path $statusTemp 'cache')
    GOTMPDIR = (Join-Path $statusTemp 'gotmp')
    TEMP = (Join-Path $statusTemp 'tmp')
    TMP = (Join-Path $statusTemp 'tmp')
}
foreach ($path in @($statusTemp, $environment.GOCACHE, $environment.GOTMPDIR, $environment.TEMP)) {
    [System.IO.Directory]::CreateDirectory($path) | Out-Null
}

switch ($Phase) {
    red { $goArgs = @('test', './internal/cli', '-run', '^TestCLIStatus', '-count=1', '-json', '-mod=readonly', '-timeout=45s') }
    { $_ -in @('green', 'green-round2') } { $goArgs = @('test', './internal/cli', '-run', '^(TestCLIStatus|TestCLICommandsAndInvalidConfig$|TestCLILifecycleCannotMutateAHost$|TestJournalReadback)', '-count=1', '-json', '-mod=readonly', '-timeout=45s') }
    vet { $goArgs = @('vet', '-mod=readonly', './internal/cli') }
}

$stdoutPath = Join-Path $PSScriptRoot ($Phase + '.stdout')
$stderrPath = Join-Path $PSScriptRoot ($Phase + '.stderr')
$recordPath = Join-Path $PSScriptRoot ($Phase + '.json')
foreach ($path in @($stdoutPath, $stderrPath, $recordPath)) {
    if (Test-Path -LiteralPath $path) { throw 'Evidence exists; refusing to overwrite' }
}
$inputs = @('go.mod', 'go.sum')
$inputs += Get-ChildItem -LiteralPath (Join-Path $moduleRoot 'internal') -Recurse -File -Filter '*.go' | ForEach-Object {
    [System.IO.Path]::GetRelativePath($moduleRoot, $_.FullName).Replace('\', '/')
}
$hashes = [ordered]@{}
foreach ($path in ($inputs | Sort-Object)) {
    $hashes[$path] = (Get-FileHash -LiteralPath (Join-Path $moduleRoot $path) -Algorithm SHA256).Hash.ToLowerInvariant()
}
$psi = [System.Diagnostics.ProcessStartInfo]::new()
$psi.FileName = (Get-Command go).Source
$psi.WorkingDirectory = $moduleRoot
$psi.UseShellExecute = $false
$psi.RedirectStandardOutput = $true
$psi.RedirectStandardError = $true
foreach ($arg in $goArgs) { $psi.ArgumentList.Add($arg) }
foreach ($entry in $environment.GetEnumerator()) { $psi.Environment[$entry.Key] = $entry.Value }
$process = [System.Diagnostics.Process]::new()
$process.StartInfo = $psi
$start = [DateTimeOffset]::UtcNow
$stdoutFile = [System.IO.File]::Create($stdoutPath)
$stderrFile = [System.IO.File]::Create($stderrPath)
$timedOut = $false
try {
    $process.Start() | Out-Null
    $stdoutTask = $process.StandardOutput.BaseStream.CopyToAsync($stdoutFile)
    $stderrTask = $process.StandardError.BaseStream.CopyToAsync($stderrFile)
    if (-not $process.WaitForExit(55000)) {
        $timedOut = $true
        $process.Kill($true)
        $process.WaitForExit()
    }
    $stdoutTask.GetAwaiter().GetResult() | Out-Null
    $stderrTask.GetAwaiter().GetResult() | Out-Null
    $code = $process.ExitCode
} finally {
    $stdoutFile.Dispose()
    $stderrFile.Dispose()
    $process.Dispose()
}
$counts = [ordered]@{ topPass = 0; topFail = 0; topSkip = 0; subPass = 0; subFail = 0; subSkip = 0 }
if ($Phase -ne 'vet') {
    foreach ($line in [System.IO.File]::ReadLines($stdoutPath)) {
        try { $event = $line | ConvertFrom-Json } catch { continue }
        if ($event.Test -and $event.Action -in @('pass', 'fail', 'skip')) {
            $kind = if ($event.Test.Contains('/')) { 'sub' } else { 'top' }
            $key = $kind + (Get-Culture).TextInfo.ToTitleCase($event.Action)
            $counts[$key]++
        }
    }
}
$record = [ordered]@{
    phase = $Phase
    startedUTC = $start.ToString('o')
    endedUTC = [DateTimeOffset]::UtcNow.ToString('o')
    executable = $psi.FileName
    argv = $goArgs
    cwd = $moduleRoot
    environmentOverrides = $environment
    inheritedEnvironment = 'Other process environment retained; values not recorded to avoid exposing unrelated secrets. No inherited build flags/config/toolchain/proxy permitted by the explicit overrides.'
    returncode = $code
    timedOut = $timedOut
    timeoutMilliseconds = 55000
    counts = $counts
    stdoutSHA256 = (Get-FileHash -LiteralPath $stdoutPath -Algorithm SHA256).Hash.ToLowerInvariant()
    stderrSHA256 = (Get-FileHash -LiteralPath $stderrPath -Algorithm SHA256).Hash.ToLowerInvariant()
    sourceSHA256 = $hashes
    runnerSHA256 = (Get-FileHash -LiteralPath $PSCommandPath -Algorithm SHA256).Hash.ToLowerInvariant()
    scope = 'Real loopback TLS API fixture only. No native daemon/SQLite/host lifecycle/process/artifact execution; no full suite, installs, external calls, or Git mutations.'
}
$record | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $recordPath -Encoding utf8NoBOM
[pscustomobject]$record | Select-Object phase, returncode, timedOut, counts, stdoutSHA256, stderrSHA256 | ConvertTo-Json -Depth 4
exit $code
