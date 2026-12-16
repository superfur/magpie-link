# Called by "magpie-link install / uninstall" (embedded in the program); only does what is specific to Windows.
param([Parameter(Mandatory)][ValidateSet('install', 'uninstall', 'ccgui')][string]$Action, [ValidateSet('service', 'commands')][string]$Mode = 'service')

$ErrorActionPreference = 'Stop'
$name = 'MagpieLink'
$dir = Join-Path $env:LOCALAPPDATA 'MagpieLink'
$exe = Join-Path $dir 'magpie-link.exe'
$documents = [Environment]::GetFolderPath('MyDocuments')
if (-not $documents) { throw 'The Windows Documents folder is unavailable.' }
$module = Join-Path $documents 'WindowsPowerShell\Modules\MagpieLinkLauncher'
$marker = '# Magpie Link commands'
$profileImport = @'
& {
    $module = Join-Path ([Environment]::GetFolderPath('MyDocuments')) 'WindowsPowerShell\Modules\MagpieLinkLauncher\MagpieLinkLauncher.psd1'
    if (Test-Path -LiteralPath $module) {
        Import-Module -Name $module -Global -NoClobber
    }
}
'@

# Background instances and the tray, however they were started; open ml sessions and this installer keep running.
function Stop-Instances {
    Get-ScheduledTask -TaskName $name, "${name}Tray" -ErrorAction SilentlyContinue | Stop-ScheduledTask
    Get-CimInstance Win32_Process -Filter "Name LIKE 'magpie-link.exe%'" | Where-Object {
        $_.ExecutablePath -and @($dir, $module) -contains (Split-Path -Parent $_.ExecutablePath) -and
        $_.CommandLine -notmatch '^("[^"]+"|\S+)\s+(claude|install|uninstall)(\s|$)'
    } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
}

# Windows cannot overwrite or delete a program that is running (an open ml session), but it can rename it.
function Remove-Executable($file) {
    if (-not (Test-Path -LiteralPath $file)) { return }
    for ($i = 0; $i -lt 10; $i++) {
        try { Remove-Item -Force -LiteralPath $file; return } catch { Start-Sleep -Milliseconds 200 }
    }
    Move-Item -LiteralPath $file -Destination (Join-Path ([IO.Path]::GetTempPath()) ('magpie-link.exe.old-' + [DateTime]::UtcNow.Ticks))
}

function Set-UserPath([string[]]$Remove, [string[]]$Add) {
    # Read the raw value so that entries such as %USERPROFILE%\bin stay unexpanded.
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    $old = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    $entries = @($old -split ';' | Where-Object { $_ -and $Remove -notcontains [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') })
    $known = @($entries | ForEach-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') })
    $new = ($entries + @($Add | Where-Object { $_ -and $known -notcontains $_ })) -join ';'
    if ($new -ne $old) {
        $kind = if ($new.Contains('%')) { 'ExpandString' } else { 'String' }
        $key.SetValue('Path', $new, $kind)
        # Setting any user variable this way tells running programs that the environment changed.
        [Environment]::SetEnvironmentVariable('MAGPIE_LINK_REFRESH', $null, 'User')
    }
    $key.Close()
}

function Install-Files {
    New-Item -Force -ItemType Directory -Path $dir, $module | Out-Null
    Get-ChildItem -LiteralPath $dir, $module -Filter 'magpie-link.exe.old-*' -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
    if ($env:MAGPIE_LINK_SOURCE -ne $exe) {
        Remove-Executable $exe
        Copy-Item -Force -LiteralPath $env:MAGPIE_LINK_SOURCE -Destination $exe
        Unblock-File -LiteralPath $exe
    }
    @('@echo off', '"%~dp0magpie-link.exe" claude %*') | Set-Content -Encoding Ascii -LiteralPath (Join-Path $dir 'ml.cmd')
    @('@echo off', '"%~dp0magpie-link.exe" reconnect') | Set-Content -Encoding Ascii -LiteralPath (Join-Path $dir 'ml-reconnect.cmd')
    # Up to 1.1 a second copy of the program lived beside the PowerShell module.
    Remove-Executable (Join-Path $module 'magpie-link.exe')
    Remove-Item -Force -ErrorAction SilentlyContinue -LiteralPath (Join-Path $module 'ml.cmd'), (Join-Path $module 'ml-reconnect.cmd')
    # The module makes the commands work in terminals that still have the old PATH, such as an open VS Code.
    foreach ($file in 'MagpieLinkLauncher.psd1', 'MagpieLinkLauncher.psm1') {
        Copy-Item -Force -LiteralPath (Join-Path $PSScriptRoot $file) -Destination $module
    }
    foreach ($shell in 'WindowsPowerShell', 'PowerShell') {
        $file = Join-Path $documents "$shell\profile.ps1"
        New-Item -Force -ItemType Directory -Path (Split-Path -Parent $file) | Out-Null
        if (-not (Test-Path -LiteralPath $file) -or -not (Select-String -LiteralPath $file -SimpleMatch 'MagpieLinkLauncher.psd1' -Quiet)) {
            Add-Content -LiteralPath $file -Value @('', $marker, $profileImport)
        }
    }
    Set-UserPath -Remove $module -Add $dir
}

function Remove-Tasks {
    Get-ScheduledTask -TaskName $name, "${name}Tray" -ErrorAction SilentlyContinue | Unregister-ScheduledTask -Confirm:$false
}

function Install-Tasks {
    $user = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
    $trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
    $principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
    # The tray icon is a separate small process that only reads the state of the first task.
    foreach ($task in @(@($name, 'background'), @("${name}Tray", 'tray'))) {
        $run = New-ScheduledTaskAction -Execute $exe -Argument $task[1] -WorkingDirectory $dir
        Register-ScheduledTask -TaskName $task[0] -Action $run -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
        Start-ScheduledTask -TaskName $task[0]
    }
}

# The GUI edition also installs CC GUI (https://github.com/zhukunpenglinyutong/desktop-cc-gui), pinned to the release this version was tested with.
function Install-CcGui {
    $version = '1.2.7'
    $hash = 'C9647D6AE71CDD01D8AF43017B701F9C0F3B6B761CEA11300C7DD8AE51B74C52'
    $app = Join-Path $env:LOCALAPPDATA 'CC GUI\ccgui-next.exe'
    if (-not (Test-Path -LiteralPath $app)) {
        $setup = Join-Path ([IO.Path]::GetTempPath()) "CC.GUI_${version}_x64-setup.exe"
        Write-Host "Downloading CC GUI $version ..."
        [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
        $ProgressPreference = 'SilentlyContinue'
        Invoke-WebRequest -UseBasicParsing -Uri "https://github.com/zhukunpenglinyutong/desktop-cc-gui/releases/download/v$version/CC.GUI_${version}_x64-setup.exe" -OutFile $setup
        try {
            if ((Get-FileHash -Algorithm SHA256 -LiteralPath $setup).Hash -ne $hash) { throw 'The CC GUI download does not match its checksum; nothing was installed.' }
            Start-Process -FilePath $setup -ArgumentList '/S' -Wait
        } finally { Remove-Item -Force -LiteralPath $setup -ErrorAction SilentlyContinue }
        if (-not (Test-Path -LiteralPath $app)) { throw 'CC GUI did not install. Install it by hand, then run: magpie-link ccgui' }
    }
    # CC GUI creates its data folder on first start; the channel is written there.
    $data = Join-Path $env:USERPROFILE '.ccgui-next'
    if (-not (Test-Path -LiteralPath $data)) {
        Start-Process -FilePath $app
        for ($i = 0; $i -lt 30 -and -not (Test-Path -LiteralPath $data); $i++) { Start-Sleep -Seconds 1 }
    }
    & $exe ccgui
    if ($LASTEXITCODE -ne 0) { exit 1 }
    if (-not (Get-Process -Name 'ccgui-next' -ErrorAction SilentlyContinue)) { Start-Process -FilePath $app }
}

switch ($Action) {
    'install' {
        Stop-Instances
        Install-Files
        if ($Mode -eq 'commands') { Remove-Tasks } else { Install-Tasks }
    }
    'uninstall' {
        Stop-Instances
        Remove-Tasks
        Set-UserPath -Remove $dir, $module
        foreach ($shell in 'WindowsPowerShell', 'PowerShell') {
            $file = Join-Path $documents "$shell\profile.ps1"
            if (-not (Test-Path -LiteralPath $file)) { continue }
            $text = [IO.File]::ReadAllText($file)
            $block = '(\r?\n)?' + [regex]::Escape($marker) + '\r?\n' + (($profileImport -split '\r?\n' | ForEach-Object { [regex]::Escape($_) }) -join '\r?\n') + '(\r?\n)?'
            $rest = [regex]::Replace($text, $block, '')
            if ($rest -eq $text) { continue }
            if ($rest.Trim()) { Set-Content -LiteralPath $file -Value $rest -NoNewline } else { Remove-Item -Force -LiteralPath $file }
        }
        Remove-Executable (Join-Path $module 'magpie-link.exe')
        Remove-Item -Recurse -Force -LiteralPath $module -ErrorAction SilentlyContinue
        Remove-Item -Force -ErrorAction SilentlyContinue -LiteralPath (Join-Path $dir 'ml.cmd'), (Join-Path $dir 'ml-reconnect.cmd')
        Remove-Executable $exe
    }
    'ccgui' { Install-CcGui }
}
