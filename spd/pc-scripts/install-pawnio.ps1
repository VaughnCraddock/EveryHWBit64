$dir = "$env:USERPROFILE\Downloads\GoSpec-v1.1.0-dev"
$log = @()
try {
    $p = Start-Process -FilePath "$dir\PawnIO_setup_2.2.0.exe" -ArgumentList '-install','-silent' -Wait -PassThru
    $log += "installer exit=$($p.ExitCode)"
} catch {
    $log += "installer threw: $($_.Exception.Message)"
}
try {
    $v = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\PawnIO' -ErrorAction Stop
    $log += "DisplayVersion=$($v.DisplayVersion)"
} catch {
    $log += "registry check failed: $($_.Exception.Message)"
}
try {
    $svc = Get-Service -Name 'PawnIO' -ErrorAction Stop
    $log += "service status=$($svc.Status)"
} catch {
    $log += "service check failed: $($_.Exception.Message)"
}
$log | Out-File "$dir\pawnio-install.txt" -Encoding ascii
