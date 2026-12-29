param([string]$Version = 'dev')
$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^(dev|v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?)$') { throw 'Invalid build version' }
Set-Location (Join-Path $PSScriptRoot '..')
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Force -Path dist | Out-Null
$exe = Join-Path (Get-Location) 'dist/S3Drive.exe'
go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$Version" -o $exe .
if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }
$env:S3DRIVE_TEST_EXE = $exe
go test -count=1 -run '^TestBuiltExecutableResources$' ./...
if ($LASTEXITCODE -ne 0) { throw 'Executable icon validation failed' }
# The GUI application uses redirected standard output for CLI diagnostics.
function Assert-CLI([string[]]$Arguments, [int]$ExpectedCode, [string]$ExpectedText) {
    $stdout = Join-Path $env:TEMP "s3drive-$([guid]::NewGuid()).out"
    $stderr = "$stdout.err"
    try {
        $p = Start-Process -FilePath $exe -ArgumentList $Arguments -Wait -PassThru -RedirectStandardOutput $stdout -RedirectStandardError $stderr
        if ($p.ExitCode -ne $ExpectedCode) { throw "Unexpected process exit: $($p.ExitCode)" }
        $text = (Get-Content $stdout -Raw) + (Get-Content $stderr -Raw)
        if (-not $text.Contains($ExpectedText)) { throw 'Unexpected CLI output' }
    } finally { Remove-Item $stdout,$stderr -Force -ErrorAction SilentlyContinue }
}
Assert-CLI @('--version') 0 $Version
Assert-CLI @('--check-config','--bucket=demo-bucket','--access-key-id=fake','--secret-access-key=fake','--auto-update=false') 0 'Configuration is valid.'
Assert-CLI @('--check-config','--bucket=demo-bucket','--access-key-id=fake','--secret-access-key=fake','--endpoint=https://s3.example.test','--read-only=false') 0 'Configuration is valid.'
Assert-CLI @('--check-config','--bucket=bad/bucket','--access-key-id=fake','--secret-access-key=fake') 1 'valid S3 bucket'
Assert-CLI @('--check-config','--backend=sftp','--host=files.example.test','--username=demo','--password=fake') 0 'Configuration is valid.'
Assert-CLI @('--check-config','--backend=ftps','--host=files.example.test','--username=demo','--password=fake','--tls-mode=implicit','--allow-self-signed-cert=true') 0 'Configuration is valid.'
Assert-CLI @('--check-config','--backend=ftp') 1 'Backend must be'
Assert-CLI @('--check-config','--bucket=demo-bucket','--access-key-id=fake','--secret-access-key=fake','--cache-max-size=20G','--cache-min-free-space=5G','--cache-max-age=5m','--cache-poll-interval=5s','--write-back=1s') 0 'Configuration is valid.'
Assert-CLI @('--check-config','--bucket=demo-bucket','--access-key-id=fake','--secret-access-key=fake','--cache-poll-interval=0s') 1 'cache_poll_interval'
Assert-CLI @('--check-config','--bucket=demo-bucket','--access-key-id=fake','--secret-access-key=fake','--transfers=2','--retries=10','--low-level-retries=20','--retries-sleep=10s','--timeout=5m','--connect-timeout=30s','--s3-upload-concurrency=2','--s3-chunk-size=16M') 0 'Configuration is valid.'
Assert-CLI @('--check-config','--bucket=demo-bucket','--access-key-id=fake','--secret-access-key=fake','--s3-chunk-size=4M') 1 's3_chunk_size'
$supportZip = Join-Path $env:TEMP "s3drive-support-$([guid]::NewGuid()).zip"
try {
    Assert-CLI @('--diagnostics', ('--diagnostics-output="' + $supportZip + '"')) 0 'Diagnostics saved to:'
    if (-not (Test-Path -LiteralPath $supportZip)) { throw 'Diagnostics ZIP missing' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [System.IO.Compression.ZipFile]::OpenRead($supportZip)
    try {
        if (-not $archive.GetEntry('diagnostics.txt')) { throw 'Diagnostics report missing' }
    } finally { $archive.Dispose() }
} finally { Remove-Item -LiteralPath $supportZip -Force -ErrorAction SilentlyContinue }
Copy-Item s3-drive.example.json,sftp.example.json,ftps.example.json -Destination dist -Force
Push-Location dist
try {
    $hash = (Get-FileHash S3Drive.exe -Algorithm SHA256).Hash.ToLowerInvariant()
    Set-Content -Path SHA256SUMS.txt -Value "$hash  S3Drive.exe" -Encoding ascii
} finally { Pop-Location }
