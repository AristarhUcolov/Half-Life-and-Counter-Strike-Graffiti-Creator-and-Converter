# Builds HL Graffiti into dist\.
#
#   .\build.ps1                  Windows x64 only
#   .\build.ps1 -All             every platform
#   .\build.ps1 -Version 1.2.3   with this version
param([string]$Version = "", [switch]$All)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

if (-not $Version) {
    $Version = (Select-String -Path internal\version\version.go -Pattern '^var Version = "(.*)"').Matches[0].Groups[1].Value
}
$Version = $Version.TrimStart("v")
$ldflags = "-s -w -X hlgraffiti/internal/version.Version=$Version"

go run ./tools/genres -version $Version
if ($LASTEXITCODE) { exit 1 }
if (Test-Path dist) { Remove-Item -Recurse -Force dist }

$targets = @("windows/amd64")
if ($All) { $targets = @("windows/amd64", "windows/386", "windows/arm64", "linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64") }

try {
    foreach ($t in $targets) {
        $os, $arch = $t.Split("/")
        $name = "HLGraffiti-$Version-$os-$arch"
        $out = "dist\$name"
        New-Item -ItemType Directory -Force $out | Out-Null
        $env:GOOS = $os; $env:GOARCH = $arch; $env:CGO_ENABLED = "0"
        if ($os -eq "windows") { $app = "HLGraffiti.exe"; $cli = "hlgraffiti-cli.exe"; $gui = " -H windowsgui" }
        else { $app = "hlgraffiti"; $cli = "hlgraffiti-cli"; $gui = "" }
        go build -trimpath -ldflags "$ldflags$gui" -o "$out\$app" ./cmd/hlgraffiti
        if ($LASTEXITCODE) { exit 1 }
        go build -trimpath -ldflags $ldflags -o "$out\$cli" ./cmd/hlgraffiti-cli
        if ($LASTEXITCODE) { exit 1 }
        Copy-Item README.md, LICENSE $out
        Compress-Archive -Path $out -DestinationPath "dist\$name.zip" -Force
        Remove-Item -Recurse -Force $out
        Write-Host "dist\$name.zip"
    }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}
