function Invoke-MagpieLink {
    $extensions = @($env:PATHEXT -split ';' | Where-Object { $_ })
    if ($extensions -notcontains '.EXE') {
        $env:PATHEXT = (@('.EXE') + $extensions) -join ';'
    }
    & (Join-Path $PSScriptRoot 'magpie-link.exe') @args
}

function ml { Invoke-MagpieLink claude @args }
function ml-reconnect { Invoke-MagpieLink reconnect }

Export-ModuleMember -Function ml, ml-reconnect
