function Invoke-MagpieLink {
    $extensions = @($env:PATHEXT -split ';' | Where-Object { $_ })
    if ($extensions -notcontains '.EXE') {
        $env:PATHEXT = (@('.EXE') + $extensions) -join ';'
    }
    & (Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'MagpieLink\magpie-link.exe') @args
}

function Start-MagpieClaude { Invoke-MagpieLink claude @args }
function Restart-MagpieLink { Invoke-MagpieLink reconnect }

# Aliases, because functions with these names make PowerShell warn about unapproved verbs in every new terminal.
Set-Alias -Name magpie-link -Value Invoke-MagpieLink
Set-Alias -Name ml -Value Start-MagpieClaude
Set-Alias -Name ml-reconnect -Value Restart-MagpieLink

Export-ModuleMember -Function Invoke-MagpieLink, Start-MagpieClaude, Restart-MagpieLink -Alias magpie-link, ml, ml-reconnect
