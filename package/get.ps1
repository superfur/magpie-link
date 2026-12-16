# One-line installation on Windows, also for upgrades:
#   irm https://raw.githubusercontent.com/superfur/magpie-link/main/package/get.ps1 | iex
# Downloads the latest release, checks it against SHA256SUMS and runs "magpie-link install".
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $base = $env:MAGPIE_LINK_BASE_URL
    if (-not $base) { $base = 'https://github.com/superfur/magpie-link/releases/latest/download' }
    $machine = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = if ($machine -eq 'ARM64') { 'arm64' } else { 'amd64' }
    $file = "magpie-link-cli-windows-$arch.zip"
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('magpie-link-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Downloading Magpie Link (windows-$arch)"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile "$tmp\SHA256SUMS"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$file" -OutFile "$tmp\$file"
        $want = Get-Content "$tmp\SHA256SUMS" | ForEach-Object { $hash, $entry = $_ -split '\s+', 2; if ($entry -eq $file) { $hash } }
        if (-not $want -or (Get-FileHash -Algorithm SHA256 -LiteralPath "$tmp\$file").Hash -ne $want) {
            throw 'The download does not match its checksum; nothing was installed.'
        }
        Expand-Archive -LiteralPath "$tmp\$file" -DestinationPath "$tmp\app"
        & "$tmp\app\magpie-link.exe" install @args
    } finally { Remove-Item -Recurse -Force -LiteralPath $tmp -ErrorAction SilentlyContinue }
} @args
