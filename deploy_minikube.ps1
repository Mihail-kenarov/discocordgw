# deploy_minikube.ps1
$ErrorActionPreference = "Stop"

# 1. Check if .env exists
if (-not (Test-Path ".env")) {
    Write-Error ".env file not found in current directory!"
    exit 1
}

# 2. Read .env and parse variables
Write-Host "Reading .env file..."
$envVars = @{}
Get-Content ".env" | ForEach-Object {
    if ($_ -match "^\s*([^#=]+)=(.*)$") {
        $key = $matches[1].Trim()
        $value = $matches[2].Trim()
        if (-not [string]::IsNullOrWhiteSpace($key)) {
            $envVars[$key] = $value
        }
    }
}

# 3. Check for required keys
$requiredKeys = @("CLERK_SECRET_KEY", "NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY", "CLERK_WEBHOOK_SIGNING_SECRET")
foreach ($key in $requiredKeys) {
    if (-not $envVars.ContainsKey($key)) {
        Write-Error "Missing required environment variable in .env: $key"
        exit 1
    }
}

# 4. Check for Minikube
Write-Host "Checking Minikube status..."
$minikubeStatus = minikube status --format='{{.Host}}' 2>$null
if ($minikubeStatus -ne "Running") {
    Write-Host "Minikube is not running. Starting..."
    minikube start
}

# 4b. Ensure metrics-server is enabled (Required for HPA)
Write-Host "Checking for metrics-server addon..."
$addons = minikube addons list --output=json | ConvertFrom-Json
$metricsServer = $addons | Where-Object { $_.Name -eq "metrics-server" }
if ($metricsServer.Status -ne "enabled") {
    Write-Host "metrics-server is not enabled. Enabling it now..."
    minikube addons enable metrics-server
    Write-Host "metrics-server enabled."
} else {
    Write-Host "metrics-server is already enabled."
}

# 5. Create/Update Secret
Write-Host "Creating/Updating Kubernetes secret 'clerk-secrets'..."
# Delete if exists to avoid "already exists" error on simple run, or use --dry-run=client
kubectl delete secret clerk-secrets --ignore-not-found

kubectl create secret generic clerk-secrets `
    --from-literal=CLERK_SECRET_KEY=$($envVars["CLERK_SECRET_KEY"]) `
    --from-literal=NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY=$($envVars["NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY"]) `
    --from-literal=CLERK_WEBHOOK_SIGNING_SECRET=$($envVars["CLERK_WEBHOOK_SIGNING_SECRET"])

# 6. Apply Deployment
Write-Host "Applying deployment configuration..."
kubectl apply -f deployment_all.yaml

Write-Host "Deployment applied successfully!"
Write-Host "Verify pods with: kubectl get pods"
Write-Host "Access Gateway/Frontend via: minikube service discocord-fe-service --url"
