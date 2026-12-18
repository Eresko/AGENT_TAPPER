param(
    [string]$InstallPath = "C:\Program Files\TapperAgent",
    [string]$AgentBinaryUrl = "https://github.com/Eresko/AGENT_TAPPER/releases/latest/download/tapper-agent.exe",
    [string]$NssmBinaryUrl = "https://raw.githubusercontent.com/Eresko/AGENT_TAPPER/main/nssm.exe",
    [switch]$SkipStart
)

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor 3072
$ErrorActionPreference = "Stop"

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
    [Security.Principal.WindowsBuiltInRole]::Administrator
)
if (-not $isAdmin) { throw "Запустите install.ps1 от имени Администратора." }

$serviceName = "TapperAgent"
$scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$agentPath = Join-Path $InstallPath "tapper-agent.exe"
$nssmPath = Join-Path $InstallPath "nssm.exe"

New-Item -ItemType Directory -Force -Path $InstallPath | Out-Null

$sourceAgent = Join-Path $scriptRoot "tapper-agent.exe"
if (Test-Path $sourceAgent) {
    Copy-Item -Force $sourceAgent $agentPath
} elseif (-not (Test-Path $agentPath)) {
    if ([string]::IsNullOrWhiteSpace($AgentBinaryUrl)) {
        throw "Не найден tapper-agent.exe и не задан URL GitHub Release."
    }
    Write-Output "Downloading tapper-agent.exe from $AgentBinaryUrl"
    (New-Object System.Net.WebClient).DownloadFile($AgentBinaryUrl, $agentPath)
}

$sourceNssm = Join-Path $scriptRoot "nssm.exe"
if (Test-Path $sourceNssm) {
    Copy-Item -Force $sourceNssm $nssmPath
} elseif (-not (Test-Path $nssmPath)) {
    if ([string]::IsNullOrWhiteSpace($NssmBinaryUrl)) {
        throw "Не найден nssm.exe и не задан URL для скачивания."
    }
    Write-Output "Downloading nssm.exe from $NssmBinaryUrl"
    (New-Object System.Net.WebClient).DownloadFile($NssmBinaryUrl, $nssmPath)
}

if (Get-Service -Name $serviceName -ErrorAction SilentlyContinue) {
    & $nssmPath stop $serviceName | Out-Null
    & $nssmPath remove $serviceName confirm | Out-Null
    Start-Sleep -Seconds 2
}

& $nssmPath install $serviceName $agentPath | Out-Null
& $nssmPath set $serviceName AppDirectory $InstallPath | Out-Null
& $nssmPath set $serviceName DisplayName "Tapper Agent" | Out-Null
& $nssmPath set $serviceName Description "Zero-config iiko Tapper plugin monitor and updater" | Out-Null
& $nssmPath set $serviceName Start SERVICE_AUTO_START | Out-Null
& $nssmPath set $serviceName AppStdout (Join-Path $InstallPath "service.stdout.log") | Out-Null
& $nssmPath set $serviceName AppStderr (Join-Path $InstallPath "service.stderr.log") | Out-Null

if (-not $SkipStart) { Start-Service -Name $serviceName }
Write-Output "[SUCCESS] $serviceName установлен в $InstallPath"
if (-not $SkipStart) { Write-Output "[SUCCESS] Служба запущена" }
