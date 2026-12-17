param(
    [string]$Output = "dist/verify/android/telemost-mobilecore.aar"
)

$ErrorActionPreference = 'Stop'
if (-not $env:ANDROID_HOME) { throw 'Set ANDROID_HOME to the Android SDK path.' }
if (-not $env:ANDROID_NDK_HOME) { throw 'Set ANDROID_NDK_HOME to the Android NDK path.' }

$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
if (-not [IO.Path]::IsPathRooted($Output)) { $Output = Join-Path $root $Output }
$Output = [IO.Path]::GetFullPath($Output)
$null = New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Output)

$goBin = Join-Path ((& go env GOPATH) -split [IO.Path]::PathSeparator)[0] 'bin'
$gomobile = Join-Path $goBin 'gomobile.exe'
if (-not (Test-Path -LiteralPath $gomobile)) { throw 'Install gomobile in GOPATH/bin.' }

$oldPath = $env:PATH
$oldFlags = $env:GOFLAGS
$builder = Get-Content -Raw -LiteralPath (Join-Path $root 'cmd/orcheroute-build/main.go')
$tag = [regex]::Match($builder, 'freeTURNVersion\s*=\s*"([^"\r\n]+)"')
if (-not $tag.Success) { throw 'FreeTURN version is missing from the release builder.' }
$linkerFlags = '-s -w -X github.com/samosvalishe/free-turn-proxy/mobile.version=' + $tag.Groups[1].Value
Push-Location (Join-Path $root 'components/freeturnbridge')
try {
    $env:PATH = "$goBin$([IO.Path]::PathSeparator)$oldPath"
    $env:GOFLAGS = '-mod=readonly'
    & $gomobile bind '-tags=with_gvisor,cmfa' -target=android/arm64 -androidapi 26 "-ldflags=$linkerFlags" -o $Output `
        github.com/gooog1111/orcheroute/mobilecore `
        github.com/gooog1111/orcheroute/components/freeturnbridge `
        github.com/gooog1111/orcheroute/components/telemostbridge/mobileadapter
    if ($LASTEXITCODE -ne 0) { throw 'Android native bindings failed to build.' }
} finally {
    Pop-Location
    $env:PATH = $oldPath
    $env:GOFLAGS = $oldFlags
}
