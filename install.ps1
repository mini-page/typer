$ErrorActionPreference = "Stop"

# Detect architecture
$arch = "amd64" # Standard windows x64

$binaryName = "typer-windows-$arch.exe"
$downloadUrl = "https://github.com/mini-page/typer/releases/latest/download/$binaryName"

$installDir = "$HOME\AppData\Local\Programs\typer"
If (!(Test-Path $installDir)) {
    New-Item -ItemType Directory -Path $installDir | Out-Null
}

$targetPath = "$installDir\typer.exe"

Write-Host "Installing typer TUI..." -ForegroundColor Cyan
Write-Host "Downloading from: $downloadUrl" -ForegroundColor Gray

# Download binary or build from source
try {
    Invoke-RestMethod -Uri $downloadUrl -OutFile $targetPath -ErrorAction Stop
} catch {
    Write-Host "Release binary not found; building from source..." -ForegroundColor Yellow
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        Write-Error "Go is required to build typer from source."
        Exit 1
    }
    $tmp = Join-Path $env:TEMP "typer-build"
    if (Test-Path $tmp) { Remove-Item $tmp -Recurse -Force }
    git clone --depth 1 https://github.com/mini-page/typer.git $tmp
    Push-Location $tmp
    go build -o $targetPath .
    Pop-Location
    Remove-Item $tmp -Recurse -Force
}

# Check if path is in environment
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -split ';' -notcontains $installDir) {
    Write-Host "Adding $installDir to User Path..." -ForegroundColor Gray
    [Environment]::SetEnvironmentVariable("Path", $userPath + ";$installDir", "User")
    $env:Path += ";$installDir"
}

Write-Host ""
Write-Host "✓ typer successfully installed at: $targetPath" -ForegroundColor Green
Write-Host "  Please restart your terminal and run 'typer' to start playing!" -ForegroundColor Yellow
Write-Host ""
