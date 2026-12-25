$dir = "$env:USERPROFILE\Downloads\GoSpec-v1.1.0-dev"
& "$dir\gospec-spd.exe" > "$dir\spd-out.json" 2> "$dir\spd-err.txt"
"exit=$LASTEXITCODE" | Out-File "$dir\spd-done.txt" -Encoding ascii
