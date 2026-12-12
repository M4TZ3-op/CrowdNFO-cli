<#
.SYNOPSIS
    Registers the CrowdNFO CLI watch mode as a Windows scheduled task.

.EXAMPLE
    .\install-windows-task.ps1 -ExePath "C:\Program Files\CrowdNFO\crowdnfo-cli.exe" `
        -ConfigPath "C:\ProgramData\CrowdNFO\config.json"
#>
param(
    [Parameter(Mandatory = $true)]
    [string]$ExePath,

    [Parameter(Mandatory = $true)]
    [string]$ConfigPath,

    [string]$TaskName = "CrowdNFO CLI Watch",
    [string]$User = "SYSTEM"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path -LiteralPath $ExePath)) {
    throw "Executable not found: $ExePath"
}
if (-not (Test-Path -LiteralPath $ConfigPath)) {
    throw "Config file not found: $ConfigPath"
}

$action = New-ScheduledTaskAction -Execute $ExePath -Argument "watch --config `"$ConfigPath`""
$trigger = New-ScheduledTaskTrigger -AtStartup
$settings = New-ScheduledTaskSettingsSet `
    -StartWhenAvailable `
    -MultipleInstances IgnoreNew `
    -RestartCount 3 `
    -RestartInterval (New-TimeSpan -Minutes 1)

Register-ScheduledTask `
    -TaskName $TaskName `
    -Action $action `
    -Trigger $trigger `
    -Settings $settings `
    -User $User `
    -RunLevel Highest `
    -Force | Out-Null

Write-Host "Scheduled task '$TaskName' registered for user '$User'."
Write-Host "The API key must be available to that account, e.g. as a machine-wide environment variable CROWDNFO_API_KEY or via api_key_file in the config."
