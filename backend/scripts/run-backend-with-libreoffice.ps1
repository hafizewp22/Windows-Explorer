param(
  [string]$Port = "8080"
)

$ErrorActionPreference = "Stop"

function Find-Soffice {
  # 1) Prefer explicit env var
  if ($env:SOFFICE_PATH -and (Test-Path $env:SOFFICE_PATH)) {
    return $env:SOFFICE_PATH
  }

  # 2) PATH lookup
  $cmd = Get-Command soffice -ErrorAction SilentlyContinue
  if ($cmd -and $cmd.Path -and (Test-Path $cmd.Path)) {
    return $cmd.Path
  }

  $cmd2 = Get-Command soffice.exe -ErrorAction SilentlyContinue
  if ($cmd2 -and $cmd2.Path -and (Test-Path $cmd2.Path)) {
    return $cmd2.Path
  }

  # 3) Common install paths
  $candidates = @(
    "C:\\Program Files\\LibreOffice\\program\\soffice.exe",
    "C:\\Program Files (x86)\\LibreOffice\\program\\soffice.exe"
  )
  foreach ($p in $candidates) {
    if (Test-Path $p) { return $p }
  }

  return $null
}

$soffice = Find-Soffice
if ($null -eq $soffice) {
  Write-Host "LibreOffice (soffice) not found." -ForegroundColor Yellow
  Write-Host "Install LibreOffice, then set SOFFICE_PATH, e.g.:" -ForegroundColor Yellow
  Write-Host "  `$env:SOFFICE_PATH = \"C:\\Program Files\\LibreOffice\\program\\soffice.exe\"" -ForegroundColor Yellow
} else {
  $env:SOFFICE_PATH = $soffice
  Write-Host "Using SOFFICE_PATH=$soffice" -ForegroundColor Green
  try {
    & $soffice "--version" | Out-Host
  } catch {
    Write-Host "Warning: couldn't run soffice --version" -ForegroundColor Yellow
  }
}

$env:PORT = $Port

Write-Host "Starting backend (PORT=$Port)..." -ForegroundColor Cyan
Push-Location (Split-Path -Parent $MyInvocation.MyCommand.Path)
Pop-Location

# Run from backend root (scripts/ is inside backend/)
$backendRoot = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Push-Location $backendRoot
try {
  go run .
} finally {
  Pop-Location
}
