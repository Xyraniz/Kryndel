param(
    [Parameter(Mandatory = $true)][string]$QtPrefix,
    [Parameter(Mandatory = $true)][string]$Compiler,
    [string]$Ninja = (Get-Command ninja.exe -ErrorAction Stop).Source,
    [string]$BuildDirectory = (Join-Path $PSScriptRoot '../build/qt6-windows'),
    [int]$Jobs = 4
)

$ErrorActionPreference = 'Stop'
if ($env:OS -ne 'Windows_NT') { throw 'This verification requires Windows.' }
if ($Jobs -lt 1) { throw 'Jobs must be positive.' }

$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$qt = (Resolve-Path $QtPrefix).Path
$compilerPath = (Resolve-Path $Compiler).Path
$ninjaPath = (Resolve-Path $Ninja).Path
$build = [System.IO.Path]::GetFullPath($BuildDirectory)
$previousPath = $env:PATH
$previousPlatform = $env:QT_QPA_PLATFORM

function Invoke-CheckedCommand {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with code $LASTEXITCODE" }
}

Push-Location $root
try {
    $env:PATH = "$(Split-Path $compilerPath);$qt\bin;$env:PATH"
    $env:QT_QPA_PLATFORM = 'offscreen'
    Invoke-CheckedCommand cmake @('-S', 'packages/qt6/native', '-B', $build, '-G', 'Ninja',
        "-DCMAKE_MAKE_PROGRAM=$ninjaPath", "-DCMAKE_CXX_COMPILER=$compilerPath",
        "-DCMAKE_PREFIX_PATH=$qt", '-DCMAKE_BUILD_TYPE=Release',
        '-DCMAKE_CXX_FLAGS_RELEASE=-O0 -DNDEBUG', '-DBUILD_TESTING=ON')
    Invoke-CheckedCommand cmake @('--build', $build, '--parallel', "$Jobs")
    Invoke-CheckedCommand ctest @('--test-dir', $build, '--output-on-failure')

    $cli = Join-Path $build 'kry.exe'
    Invoke-CheckedCommand go @('build', '-o', $cli, './cmd/kry')
    $adapter = Join-Path $build 'kry_qt6.dll'
    if (-not (Test-Path -LiteralPath $adapter)) { throw "Missing adapter: $adapter" }
    foreach ($test in @('slot_smoke', 'event_dispatch_smoke', 'signal_order_smoke', 'signal_disconnect_smoke', 'charts_graphs_smoke')) {
        Invoke-CheckedCommand $cli @('run', "tests/qt6/$test.kry", $adapter)
    }
} finally {
    $env:PATH = $previousPath
    $env:QT_QPA_PLATFORM = $previousPlatform
    Pop-Location
}
