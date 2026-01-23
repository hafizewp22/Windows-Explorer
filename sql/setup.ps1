param(
  [string]$DbHost = "localhost",
  [int]$Port = 5432,
  [string]$AdminUser = "postgres",
  [string]$AdminPassword = "",
  [string]$Database = "windows_explorer",
  [switch]$Reset
)

$ErrorActionPreference = "Stop"

function Require-Command([string]$Name) {
  if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
    throw "Required command not found in PATH: $Name"
  }
}

if ($Database -notmatch '^[A-Za-z0-9_]+$') {
  throw "Database name must match ^[A-Za-z0-9_]+$ (got: $Database)"
}

Require-Command "psql"

$scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$migrationsDir = Join-Path $scriptRoot "migrations"
$seedDir = Join-Path $scriptRoot "seed"

if (-not (Test-Path -LiteralPath $migrationsDir)) { throw "Missing migrations dir: $migrationsDir" }
if (-not (Test-Path -LiteralPath $seedDir)) { throw "Missing seed dir: $seedDir" }

$migrationFiles = Get-ChildItem -LiteralPath $migrationsDir -Filter "*.sql" | Sort-Object -Property Name
$seedFiles = Get-ChildItem -LiteralPath $seedDir -Filter "*.sql" | Sort-Object -Property Name

if ($migrationFiles.Count -eq 0) { throw "No migration files found in: $migrationsDir" }
if ($seedFiles.Count -eq 0) { throw "No seed files found in: $seedDir" }

if ([string]::IsNullOrWhiteSpace($AdminPassword)) {
  if (-not [string]::IsNullOrWhiteSpace($env:PGPASSWORD)) {
    $AdminPassword = $env:PGPASSWORD
  } else {
    $secure = Read-Host -Prompt "Postgres password for user '$AdminUser'" -AsSecureString
    $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    try {
      $AdminPassword = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)
    } finally {
      [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
    }
  }
}

if ([string]::IsNullOrWhiteSpace($AdminPassword)) {
  throw "AdminPassword is required (param -AdminPassword or env:PASSWORD via PGPASSWORD)"
}

$env:PGPASSWORD = $AdminPassword

Write-Host "Creating database '$Database' if needed..."
try {
  if ($Reset) {
    Write-Host "Reset=true: dropping and recreating database '$Database'..."
    psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d postgres -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '$Database' AND pid <> pg_backend_pid();" | Out-Host
    psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d postgres -c "DROP DATABASE IF EXISTS $Database;" | Out-Host
    psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d postgres -c "CREATE DATABASE $Database;" | Out-Host
  }

  $exists = (psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname = '$Database';").Trim()
  if ($exists -ne "1") {
    psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d postgres -c "CREATE DATABASE $Database;" | Out-Host
  } else {
    Write-Host "Database already exists."
  }

  Write-Host "Running migrations..."
  foreach ($mf in $migrationFiles) {
    Write-Host ("- " + $mf.Name)
    psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d $Database -f $mf.FullName | Out-Host
  }

  Write-Host "Seeding data..."
  foreach ($sf in $seedFiles) {
    Write-Host ("- " + $sf.Name)
    psql -v ON_ERROR_STOP=1 -h $DbHost -p $Port -U $AdminUser -d $Database -f $sf.FullName | Out-Host
  }
} finally {
  Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue
}

Write-Host "Done. Example DATABASE_URL (fill your password):"
Write-Host "postgres://${AdminUser}:<password>@${DbHost}:${Port}/${Database}?sslmode=disable"
