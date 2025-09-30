# ==============================
# Deployment Script (PowerShell)
# ==============================

# Variables
$GO_VERSION     = "1.25.1"
$BINARY_NAME    = "discocordgw"
$IMAGE_NAME     = "discocordgw"
$CONTAINER_NAME = "discocordgw"

Write-Host "=== Deployment starting ==="

# Show Docker info
docker info

# Ensure network exists
$networkExists = docker network inspect discocord_net > $null 2>&1
if ($LASTEXITCODE -ne 0) {
    Write-Host "Creating docker network: discocord_net"
    docker network create discocord_net
} else {
    Write-Host "Docker network 'discocord_net' already exists."
}

# Stop & remove container if it exists
$containerExists = docker ps -a --filter "name=$CONTAINER_NAME" --format "{{.Names}}"
if ($containerExists -eq $CONTAINER_NAME) {
    Write-Host "Removing existing container: $CONTAINER_NAME"
    docker rm -f $CONTAINER_NAME
}

# Remove old image if it exists
$imageExists = docker images -q $IMAGE_NAME
if ($imageExists) {
    Write-Host "Removing old image: $IMAGE_NAME"
    docker rmi -f $IMAGE_NAME
}

# Build new image
Write-Host "Building new Docker image: $IMAGE_NAME"
docker build -t $IMAGE_NAME .

# Run container
Write-Host "Starting new container: $CONTAINER_NAME"
docker run -d --name $CONTAINER_NAME --network discocord_net -p 8090:8080 $IMAGE_NAME

Write-Host "=== Deployment completed successfully ==="
