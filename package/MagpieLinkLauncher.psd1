@{
    RootModule = 'MagpieLinkLauncher.psm1'
    ModuleVersion = '1.1.0'
    GUID = 'ee6df02b-62ad-4d64-8c6f-fa69d5c692de'
    Description = 'Launch Claude Code and reconnect the local Magpie Link tunnel.'
    FunctionsToExport = @('Invoke-MagpieLink', 'Start-MagpieClaude', 'Restart-MagpieLink')
    CmdletsToExport = @()
    VariablesToExport = @()
    AliasesToExport = @('magpie-link', 'ml', 'ml-reconnect')
}
