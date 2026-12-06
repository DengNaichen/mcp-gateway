param(
    [Parameter(Mandatory)] [ValidateSet('dev', 'stable')] [string] $Channel,
    [ValidateSet('amd64', 'arm64')] [string[]] $Arch = @('amd64', 'arm64'),
    [switch] $Signed,
    [string] $ReleaseAssets
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path $PSScriptRoot
$profiles = Get-Content (Join-Path $root 'internal/buildinfo/profiles.json') -Raw | ConvertFrom-Json
$profile = $profiles.$Channel
$build = Join-Path $root "build/$Channel"
$helper = "$($profile.slug)-hook.exe"
$cli = "$($profile.cli).exe"
if ($ReleaseAssets) {
    if (!$Signed) { throw 'Release assets require signing' }
    New-Item -ItemType Directory -Force -Path $ReleaseAssets | Out-Null
}

function Assert-PeMachine($File, $Machine) {
    $reader = [IO.BinaryReader]::new([IO.File]::OpenRead($File))
    try {
        if ($reader.ReadUInt16() -ne 0x5a4d) { throw "$File is missing the MZ header" }
        $reader.BaseStream.Position = 0x3c
        $reader.BaseStream.Position = $reader.ReadInt32()
        if ($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne $Machine) {
            throw "$File has the wrong PE architecture"
        }
    } finally { $reader.Dispose() }
}

function Assert-Signed($File) {
    if ($Signed -and (Get-AuthenticodeSignature -LiteralPath $File).Status -ne 'Valid') {
        throw "$File has no valid Authenticode signature"
    }
}

$setup = $null
foreach ($arch in $Arch) {
    $target = Join-Path $build "windows-$arch"
    $machine = if ($arch -eq 'amd64') { 0x8664 } else { 0xaa64 }
    foreach ($name in @("$($profile.name).exe", $cli, $helper)) {
        $file = Join-Path $target $name
        Assert-PeMachine $file $machine
        Assert-Signed $file
    }
    $installers = @(Get-ChildItem -LiteralPath $target -Filter "$($profile.slug)-setup-*-$arch.exe")
    if ($installers.Count -ne 1) { throw "Expected one installer for $arch" }
    Assert-Signed $installers[0].FullName
    if ($arch -eq 'amd64') { $setup = $installers[0].FullName }
    if ($ReleaseAssets) {
        $manifest = Join-Path $target "update-windows-$arch.json"
        $update = Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json
        $archive = Join-Path $target "$($profile.slug)-$($profiles.version)-windows-$arch.tar.gz"
        if ($update.version -ne $profiles.version -or
            $update.size -ne (Get-Item -LiteralPath $archive).Length -or
            !$update.signature -or
            !([uri]$update.url).AbsolutePath.EndsWith("/$([IO.Path]::GetFileName($archive))")) {
            throw "Invalid $arch updater manifest"
        }
        $entries = tar -tzf $archive
        foreach ($name in @("$($profile.name).exe", $cli, $helper)) {
            if ($entries -notcontains $name) { throw "Updater archive omits $name" }
        }
        Copy-Item -LiteralPath @($installers[0].FullName, $manifest, $archive) -Destination $ReleaseAssets
        Get-ChildItem -LiteralPath $target -Filter '*.delta' | Copy-Item -Destination $ReleaseAssets
        $installScript = Join-Path $target 'install.ps1'
        $shared = Join-Path $ReleaseAssets 'install.ps1'
        if (Test-Path -LiteralPath $shared) {
            if ((Get-FileHash $shared).Hash -ne (Get-FileHash $installScript).Hash) {
                throw 'PowerShell installer scripts differ by architecture'
            }
        } else {
            Copy-Item -LiteralPath $installScript -Destination $shared
        }
    }
}

# The Windows x64 CI runner exercises the amd64 installer without opening the GUI.
if ($setup) {
    $app = Join-Path $env:LOCALAPPDATA "Programs/$($profile.name)"
    $remove = Join-Path $app 'Uninstall.exe'
    if (Test-Path -LiteralPath $app) { throw "Smoke test requires a fresh install directory: $app" }
    try {
        for ($attempt = 0; $attempt -lt 2; $attempt++) {
            $p = Start-Process -FilePath $setup -ArgumentList '/S' -Wait -PassThru
            if ($p.ExitCode -ne 0) { throw "Installer failed with exit code $($p.ExitCode)" }
            $paths = [Environment]::GetEnvironmentVariable('Path', 'User') -split ';'
            if (@($paths | Where-Object { $_ -eq $app }).Count -ne 1) {
                throw 'Installer did not add the CLI to the user PATH exactly once'
            }
            & (Join-Path $app $cli) --help | Out-Null
            Assert-PeMachine (Join-Path $app $helper) 0x8664
            Assert-Signed $remove
        }
    } finally {
        if (Test-Path -LiteralPath $remove) {
            $p = Start-Process -FilePath $remove -ArgumentList '/S' -Wait -PassThru
            if ($p.ExitCode -ne 0) { throw "Uninstaller failed with exit code $($p.ExitCode)" }
            # NSIS can finish from a temporary process after the launcher exits.
            $deadline = [DateTime]::UtcNow.AddSeconds(15)
            while ((Test-Path -LiteralPath $app) -and [DateTime]::UtcNow -lt $deadline) {
                Start-Sleep -Milliseconds 250
            }
        }
        if ((Test-Path -LiteralPath $app) -or
            ([Environment]::GetEnvironmentVariable('Path', 'User') -split ';') -contains $app) {
            throw 'Uninstaller left the app or its PATH entry behind'
        }
    }
}
