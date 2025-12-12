# ==============================
# Deployment Script (PowerShell)
# ==============================

# Variables
$GO_VERSION     = "1.25.1"
$IMAGE_NAME     = "discocordgw"
$NETWORK_NAME   = "discocord_net"
$SCALE_GATEWAY  = 2   # adjust replicas of the Go gateway

Write-Host "=== Deployment starting ==="

# Show Docker info
docker info

# Ensure network exists
$networkExists = docker network inspect $NETWORK_NAME > $null 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "Creating docker network: $NETWORK_NAME"
    docker network create $NETWORK_NAME
} else {
    Write-Host "Docker network '$NETWORK_NAME' already exists."
}

# Compose deploy (build images and start NGINX + gateway)
Write-Host "Building and deploying via docker compose..."

# Stop existing stack if running
docker compose down

# Build & start with scaling
docker compose up -d --build --scale gateway=$SCALE_GATEWAY

Write-Host "=== Deployment completed successfully ==="
