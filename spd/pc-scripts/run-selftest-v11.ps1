$dir = "$env:USERPROFILE\Downloads\GoSpec-v1.1.0"
Set-Location $dir
& "$dir\gospec-cli.exe" selftest -dir "$dir" > "$dir\selftest.log" 2>&1
"exit=$LASTEXITCODE" | Out-File "$dir\done.txt" -Encoding ascii
