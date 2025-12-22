<# run_k8s_k6.ps1 — Autoscaling Test Launcher with Port Forwarding #>

# 0. Check Arguments Early
if ($args.Count -lt 1) {
    Write-Error "No k6 script specified. Usage: ./run_k8s_k6.ps1 <script.js> [args...]"
    exit 1
}

$k6Script = $args[0]
$extraArgs = if ($args.Count -gt 1) { $args[1..($args.Count - 1)] } else { @() }

# 1. Load Environment Variables
$envFile = ".\.env"
if (Test-Path $envFile) {
    Get-Content $envFile | ForEach-Object {
        if (-not ([string]::IsNullOrWhiteSpace($_) -or $_.TrimStart().StartsWith('#'))) {
            $parts = $_ -split '=', 2
            if ($parts.Length -eq 2) {
                [Environment]::SetEnvironmentVariable($parts[0].Trim(), $parts[1].Trim())
            }
        }
    }
    Write-Host "Loaded .env file."
}

# 2. Setup Port Forwarding
# 'minikube service' blocks on Windows, so we use kubectl port-forward in the background.
$localPort = 8090
$remotePort = 8080
$serviceName = "svc/discocord-gw"

Write-Host "Starting background port-forward: localhost:$localPort -> ${serviceName}:$remotePort"

# Start kubectl port-forward as a background process
$pfProcess = Start-Process -FilePath "kubectl" `
    -ArgumentList "port-forward", $serviceName, "$($localPort):$($remotePort)" `
    -PassThru -NoNewWindow

# Give it a moment to establish connection
Start-Sleep -Seconds 3

# Verify process is still running
if ($pfProcess.HasExited) {
    Write-Error "Port-forwarding failed to start. Check if port $localPort is already in use."
    exit 1
}

try {
    # Set the Gateway URL for the test
    $env:GATEWAY_BASE_URL = "http://localhost:$localPort"
    Write-Host "Targeting Gateway at: $env:GATEWAY_BASE_URL"

    # 3. Run k6
    Write-Host "Starting k6 test..."
    Write-Host "Command: k6 run $extraArgs $k6Script"
    
    # We use Invoke-Expression or direct call. Direct call is safer.
    k6 run @extraArgs $k6Script

} finally {
    # 4. Cleanup
    Write-Host "Cleaning up port-forward process..."
    if (-not $pfProcess.HasExited) {
        Stop-Process -Id $pfProcess.Id -Force
    }
    Write-Host "Done."
}
