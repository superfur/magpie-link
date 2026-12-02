param([switch]$CommandsOnly)

$ErrorActionPreference = 'Stop'
$source = Join-Path $PSScriptRoot 'magpie-link.exe'
$documents = [Environment]::GetFolderPath('MyDocuments')
if (-not $documents) { throw 'The Windows Documents folder is unavailable.' }

function Get-ExecutableHash($file) {
    $sha256 = [Security.Cryptography.SHA256]::Create()
    try {
        $stream = [IO.File]::OpenRead($file)
        try { [Convert]::ToBase64String($sha256.ComputeHash($stream)) } finally { $stream.Dispose() }
    } finally { $sha256.Dispose() }
}

# Keep the executable beside the PowerShell module so it can run in integrated terminals with a different PATH.
$commands = Join-Path $documents 'WindowsPowerShell\Modules\MagpieLinkLauncher'
New-Item -Force -ItemType Directory -Path $commands | Out-Null
$commandExe = Join-Path $commands 'magpie-link.exe'
if (-not (Test-Path -LiteralPath $commandExe) -or (Get-ExecutableHash $commandExe) -ne (Get-ExecutableHash $source)) {
    Copy-Item -Force -LiteralPath $source -Destination $commandExe
}
foreach ($file in @('MagpieLinkLauncher.psd1', 'MagpieLinkLauncher.psm1')) {
    Copy-Item -Force -LiteralPath (Join-Path $PSScriptRoot $file) -Destination $commands
}
@('@echo off', '"%~dp0magpie-link.exe" claude %*') | Set-Content -Encoding Ascii -LiteralPath (Join-Path $commands 'ml.cmd')
@('@echo off', '"%~dp0magpie-link.exe" reconnect') | Set-Content -Encoding Ascii -LiteralPath (Join-Path $commands 'ml-reconnect.cmd')

$profileImport = @'
& {
    $module = Join-Path ([Environment]::GetFolderPath('MyDocuments')) 'WindowsPowerShell\Modules\MagpieLinkLauncher\MagpieLinkLauncher.psd1'
    if (Test-Path -LiteralPath $module) {
        Import-Module -Name $module -Global -NoClobber
    }
}
'@
foreach ($shell in @('WindowsPowerShell', 'PowerShell')) {
    $profileDir = Join-Path $documents $shell
    $profileFile = Join-Path $profileDir 'profile.ps1'
    New-Item -Force -ItemType Directory -Path $profileDir | Out-Null
    if (-not (Test-Path -LiteralPath $profileFile) -or -not (Select-String -LiteralPath $profileFile -SimpleMatch 'MagpieLinkLauncher.psd1' -Quiet)) {
        Add-Content -LiteralPath $profileFile -Value @('', '# Magpie Link commands', $profileImport)
    }
}
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$pathEntries = $userPath -split ';' | ForEach-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') }
if ($pathEntries -notcontains $commands) {
    $updatedPath = ($userPath, $commands | Where-Object { $_ }) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $updatedPath, 'User')
}
Write-Host 'Commands installed for this user. Open a new terminal and run ml or ml-reconnect.'
if ($CommandsOnly) { return }

$config = $env:MAGPIE_LINK_CONFIG
if (-not $config) { $config = Join-Path $env:APPDATA 'magpie-link\config.json' }
if (-not (Test-Path -LiteralPath $config)) {
    & $source init
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the Magpie Link configuration.' }
    Write-Host 'Fill in the configuration above, then run install.cmd again to set up credentials and start the tunnel.'
    return
}

$dir = Join-Path $env:LOCALAPPDATA 'MagpieLink'
$name = 'MagpieLink'
$user = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
New-Item -Force -ItemType Directory -Path $dir | Out-Null
$exe = Join-Path $dir 'magpie-link.exe'
& $source setup
if ($LASTEXITCODE -ne 0) { throw 'Check your local configuration and password store.' }
$tasks = Get-ScheduledTask -TaskName $name,"${name}Tray" -ErrorAction SilentlyContinue
foreach ($task in $tasks) { Stop-ScheduledTask -InputObject $task }
Copy-Item -Force -LiteralPath $source -Destination $exe
$action = New-ScheduledTaskAction -Execute $exe -Argument 'background' -WorkingDirectory $dir
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName $name -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
Start-ScheduledTask -TaskName $name
# The tray icon is a separate small process that only reads the state of the task above.
$trayAction = New-ScheduledTaskAction -Execute $exe -Argument 'tray' -WorkingDirectory $dir
Register-ScheduledTask -TaskName "${name}Tray" -Action $trayAction -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
Start-ScheduledTask -TaskName "${name}Tray"
& $exe wait
if ($LASTEXITCODE -ne 0) {
    Write-Warning 'The background task has not answered. Check forward.log, or open a new terminal and run ml-reconnect.'
} else {
    Write-Host "Installed and started. Open the panel with: & '$exe' ui"
}
