# Puts edxhub on this PC, for you alone. Nothing here needs an administrator.
# It downloads edxhub, checks it against the release's checksums, and lets it install itself from the signed store.
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  $repo = 'https://github.com/Edx-X11/EDX-Software-Hub/releases/latest/download'
  $chip = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  $arch = switch ($chip) { 'AMD64' { 'amd64' } 'ARM64' { 'arm64' } 'x86' { '386' } default { throw "There's no edxhub for $chip yet" } }
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ('edxhub-' + [Guid]::NewGuid())
  New-Item -ItemType Directory $tmp | Out-Null
  try {
    Invoke-WebRequest "$repo/SHA256SUMS" -OutFile "$tmp\sums" -UseBasicParsing
    $line = Get-Content "$tmp\sums" | Where-Object { $_ -match "^([0-9a-f]{64}) [ *](edxhub-[0-9][0-9A-Za-z.]*-windows-$arch\.exe)$" } | Select-Object -First 1
    if (-not $line) { throw "There's no edxhub for Windows on $arch yet" }
    $want, $file = $line -split ' [ *]', 2
    Write-Host "Getting $file"
    Invoke-WebRequest "$repo/$file" -OutFile "$tmp\edxhub.exe" -UseBasicParsing
    if ((Get-FileHash "$tmp\edxhub.exe" -Algorithm SHA256).Hash -ne $want) { throw "The download isn't the file that was released, so it was thrown away" }
    & "$tmp\edxhub.exe" install edxhub
    if ($LASTEXITCODE) { throw "edxhub couldn't install itself" }
    $bin = Join-Path $env:LOCALAPPDATA 'EDX Hub\bin'
    $path = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($path -split ';') -notcontains $bin) {
      [Environment]::SetEnvironmentVariable('Path', (@($path, $bin) | Where-Object { $_ }) -join ';', 'User')
      $env:Path += ";$bin"
      Write-Host "Added edxhub to your Path. Open a new terminal to use it."
    }
  } finally { Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue }
}
