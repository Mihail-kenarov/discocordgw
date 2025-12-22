# DiscoCord Kubernetes Deployment Guide

This document explains the local Kubernetes deployment process for DiscoCord using Minikube, highlighting the Nginx Sidecar architecture and Autoscaling (HPA) behavior.

## 1. Architecture Overview

We utilize a **Sidecar Pattern** for the API Gateway to combine the security of Nginx with the logic of Go.

```mermaid
graph TD
    User([User]) -->|Port Forward/NodePort| Pod
    
    subgraph "Gateway Pod (discocord-gw)"
        Nginx[("Nginx Container (Sidecar)")]
        GoApp[("Go Gateway App")]
        
        Nginx --"Proxy Pass (localhost:8080)"--> GoApp
    end
    
    GoApp -->|HTTP| Users[("User Service")]
    GoApp -->|HTTP| Guilds[("Guild Service")]
    GoApp -->|HTTP| Chat[("Chat Service")]
    
    style Nginx fill:#009688,stroke:#333,stroke-width:2px,color:white
    style GoApp fill:#00ADD8,stroke:#333,stroke-width:2px,color:white
```

### Why this design?
*   **Nginx (Port 80)**: Handles **CORS**, **Rate Limiting**, and Request Validation before traffic ever reaches the application.
*   **Go App (Port 8080)**: Handles **Authentication** (Clerk), Token parsing, and business routing.

---

## 2. Autoscaling (HPA) & Load Management

All microservices are configured with **Horizontal Pod Autoscalers (HPA)** to handle traffic spikes.

### Configuration
| Service | Min Pods | Max Pods | CPU Target |
|---------|----------|----------|------------|
| **discocord-gw** | 1 | 10 | 50% |
| **discocord-cs** | 1 | 10 | 50% |
| **discocord-gs** | 1 | 10 | 50% |
| **discocord-us** | 1 | 10 | 50% |
| **discocord-fe** | 1 | 10 | 50% |

*   **Scaling Trigger**: If a pod's CPU usage exceeds **50% of the requested CPU** (50m), Kubernetes spins up new replicas.
*   **Scaling Limit**: The system can scale up to **10 replicas** per service (Total ~50 pods max).

---

## 3. Infrastructure Resources

### Databases
*   **RabbitMQ**: Message Bus (1 Replicas, 1Gi Persistent Storage).
*   **ScyllaDB**: Chat History (1 Replicas, 2Gi Persistent Storage).
*   **Postgres**: User & Guild Data (1 Replicas each, 1Gi Persistent Storage).

### Deployment Script: `deploy_minikube.ps1`
Run this script to set up the entire cluster automatically:
1.  **Starts Minikube** (if stopped).
2.  **Enables Metrics Server** (Required for HPA).
3.  **Syncs Secrets** from `.env`.
4.  **Applies Configs** (`deployment_all.yaml`) including Nginx ConfigMaps.

```powershell
.\deploy_minikube.ps1
```

## 4. Troubleshooting
**Verify Nginx Sidecar**:
```bash
kubectl get pods -l app=discocord-gw
# Should show "2/2" (Nginx + GoApp)
```

**Monitor Autoscaling**:
```bash
kubectl get hpa -w
# Watch REPLICAS column increase under load
```
