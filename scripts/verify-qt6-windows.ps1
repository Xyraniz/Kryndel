param(
    [Parameter(Mandatory = $true)][string]$QtPrefix,
    [Parameter(Mandatory = $true)][string]$Compiler,
    [string]$Ninja = (Get-Command ninja.exe -ErrorAction Stop).Source,
    [string]$BuildDirectory = (Join-Path $PSScriptRoot '../build/qt6-windows'),
    [int]$Jobs = 4,
    [switch]$VerifyDeployment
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

function Test-KryndelQtAdapter {
    param([string]$Cli, [string]$Adapter)
    foreach ($test in @('slot_smoke', 'event_dispatch_smoke', 'wait_dispatch_smoke', 'signal_order_smoke', 'signal_disconnect_smoke', 'charts_graphs_smoke', 'application_exec_smoke', 'application_args_smoke')) {
        Invoke-CheckedCommand $Cli @('run', "tests/qt6/$test.kry", $Adapter)
    }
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
    Test-KryndelQtAdapter $cli $adapter

    if ($VerifyDeployment) {
        $deployment = Join-Path $build ('deployment-check-' + [guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Path $deployment | Out-Null
        Invoke-CheckedCommand (Join-Path $qt 'bin/windeployqt.exe') @(
            '--release', '--no-translations', '--compiler-runtime', '--dir', $deployment, $adapter)
        Copy-Item -LiteralPath $cli, $adapter -Destination $deployment
        # windeployqt selects the desktop platform plugin. The smoke tests run offscreen.
        Copy-Item -LiteralPath (Join-Path $qt 'plugins/platforms/qoffscreen.dll') -Destination (Join-Path $deployment 'platforms')

        $pluginPath = $env:QT_PLUGIN_PATH
        $platformPluginPath = $env:QT_QPA_PLATFORM_PLUGIN_PATH
        $qmlPath = $env:QML_IMPORT_PATH
        $qml2Path = $env:QML2_IMPORT_PATH
        $sdkPath = $env:PATH
        try {
            $env:PATH = "$deployment;$env:SystemRoot\System32;$env:SystemRoot"
            $env:QT_PLUGIN_PATH = $null
            $env:QT_QPA_PLATFORM_PLUGIN_PATH = $null
            $env:QML_IMPORT_PATH = $null
            $env:QML2_IMPORT_PATH = $null
            Test-KryndelQtAdapter (Join-Path $deployment 'kry.exe') (Join-Path $deployment 'kry_qt6.dll')
        } finally {
            $env:PATH = $sdkPath
            $env:QT_PLUGIN_PATH = $pluginPath
            $env:QT_QPA_PLATFORM_PLUGIN_PATH = $platformPluginPath
            $env:QML_IMPORT_PATH = $qmlPath
            $env:QML2_IMPORT_PATH = $qml2Path
        }
        Write-Output "Verified deployment retained at $deployment"
    }
} finally {
    $env:PATH = $previousPath
    $env:QT_QPA_PLATFORM = $previousPlatform
    Pop-Location
}
