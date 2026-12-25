$dir = "$env:USERPROFILE\Downloads\GoSpec-v1.1.0"
$p = Start-Process -FilePath "$dir\GoSpec.exe" -PassThru
Start-Sleep -Seconds 15
$p.Refresh()
"ALIVE pid=$($p.Id) title=$($p.MainWindowTitle)" | Out-File "$dir\guitest.txt" -Encoding ascii
Stop-Process -Id $p.Id -Force
