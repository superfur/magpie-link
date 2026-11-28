$ErrorActionPreference = 'Stop'
$dir = Join-Path $env:LOCALAPPDATA 'MagpieLink'
$name = 'MagpieLink'
$user = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
New-Item -Force -ItemType Directory -Path $dir | Out-Null
$exe = Join-Path $dir 'magpie-link.exe'
$source = Join-Path $PSScriptRoot 'magpie-link.exe'
& $source setup
if ($LASTEXITCODE -ne 0) { throw 'Check your local configuration and password store.' }
$task = Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue
if ($task) { Stop-ScheduledTask -InputObject $task }
Copy-Item -Force -LiteralPath (Join-Path $PSScriptRoot 'magpie-link.exe') -Destination $exe
$action = New-ScheduledTaskAction -Execute $exe -Argument 'background'
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName $name -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
Start-ScheduledTask -TaskName $name
# The tray icon is a separate small process that only reads the state of the task above.
$trayTask = Get-ScheduledTask -TaskName "${name}Tray" -ErrorAction SilentlyContinue
if ($trayTask) { Stop-ScheduledTask -InputObject $trayTask }
$trayAction = New-ScheduledTaskAction -Execute $exe -Argument 'tray'
Register-ScheduledTask -TaskName "${name}Tray" -Action $trayAction -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
Start-ScheduledTask -TaskName "${name}Tray"
& $exe wait
if ($LASTEXITCODE -ne 0) { Write-Warning 'The background task has not answered yet; check forward.log before running ui.' }
Write-Host "Installed and started. Open the panel with: & '$exe' ui"
