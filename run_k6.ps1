<# run-k6.ps1 — read .env, set env vars, then run k6 #>

# Path to .env (adjust if needed)
$envFile = ".\.env"

if (-not (Test-Path $envFile)) {
    Write-Error "Env file '$envFile' not found."
    exit 1
}

# Read .env, set each var
Get-Content $envFile | ForEach-Object {
    # Skip empty or comment lines
    if ([string]::IsNullOrWhiteSpace($_) -or $_.TrimStart().StartsWith('#')) {
        return
    }
    # Split on first '='
    $parts = $_ -split '=', 2
    if ($parts.Length -ne 2) {
        return
    }
    $name = $parts[0].Trim()
    $value = $parts[1].Trim()
    if (-not [string]::IsNullOrWhiteSpace($name)) {
        # Set environment variable for current process
        [Environment]::SetEnvironmentVariable($name, $value)
        # Optionally: print for debugging
        Write-Host "Set env var $name = $value"
    }
}

# Now run k6 with all arguments passed to this script
# E.g. PS> ./run-k6.ps1 load_testing/script.js
if ($args.Count -lt 1) {
    Write-Error "No k6 script specified. Usage: ./run-k6.ps1 <script.js> [-- <additional k6 flags>]"
    exit 1
}

# Build the k6 command
$k6Script = $args[0]
# Grab any extra args (e.g. --vus 20)
#
# `  This supports:
#     ./run-k6.ps1 path\to\script.js --vus 20 --duration 1m
#
$extra = if ($args.Count -gt 1) { $args[1..($args.Count - 1)] } else { @() }

# Run k6
# Note: this inherits the env vars we just set
Write-Host "Running: k6 run $($extra -join ' ') $k6Script"
k6 run @extra $k6Script
