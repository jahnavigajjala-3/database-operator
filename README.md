# Database Operator

[![Go Version](https://img.shields.io/badge/go-v1.24%2B-blue)](https.golang.org)
[![Kubernetes](https://img.shields.io/badge/kubernetes-v1.36%2B-326ce5.svg)](https://kubernetes.io/)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

An enterprise-grade Kubernetes Operator built with [Kubebuilder](https://book.kubebuilder.io) and `controller-runtime` to automate the provisioning, credential management, stateful persistence, networking, and lifecycle of database instances on Kubernetes.

---

## 🌟 Features

- **Multi-Engine Support**: Seamlessly provisions and manages **PostgreSQL** and **MySQL** database instances.
- **Automated Credential Management**: Automatically generates secure database credentials and stores them in Kubernetes `Secret` resources (`<db-name>-credentials`).
- **Stateful Persistence**: Manages 1-replica `StatefulSet` resources with `PersistentVolumeClaim` templates configured to the requested storage size (e.g., `5Gi`).
- **Cluster Networking**: Exposes database instances inside the cluster using dedicated `ClusterIP` Services on engine standard ports (`5432` for Postgres, `3306` for MySQL).
- **Status & Health Conditions**: Tracks readiness using standard Kubernetes API conditions (`Ready`, `Available`, `Progressing`).
- **Kubectl Printer Columns**: Custom CLI view displaying `ENGINE`, `VERSION`, `STORAGE`, `READY`, and `AGE` directly in `kubectl get databases`.
- **Garbage Collection**: Sets `OwnerReference` on all managed sub-resources (`Secret`, `StatefulSet`, `Service`) for automated cleanup when a Database CR is deleted.

---

## 🏗️ Architecture

When a `Database` Custom Resource (CR) is declared, the reconciler automatically creates and manages the following topology:

```mermaid
graph TD
    CR[Database Custom Resource] -->|Reconciles| Controller[Database Controller]
    Controller -->|Creates / Manages| Secret["Secret (<name>-credentials)"]
    Controller -->|Creates / Manages| Sts["StatefulSet (<name>)"]
    Controller -->|Creates / Manages| Svc["Service (<name>)"]
    Sts -->|Mounts| PVC["PVC (Storage Claim)"]
    Sts -->|References| Secret
    Svc -->|Routes Port 5432/3306| Sts
```

---

## 📋 API Specification

Example `Database` Custom Resource manifest:

```yaml
apiVersion: databases.jahnavi.dev/v1alpha1
kind: Database
metadata:
  name: database-sample
  namespace: default
spec:
  engine: postgres      # Supported: 'postgres' | 'mysql'
  version: "15"          # Engine container image tag (e.g. '15', '8.0')
  storageSize: 5Gi       # Persistent Volume storage quantity (e.g. '2Gi', '10Gi')
```

### Spec Fields

| Field | Type | Required | Enum / Format | Description |
| :--- | :--- | :---: | :--- | :--- |
| `engine` | `string` | **Yes** | `postgres`, `mysql` | Database engine to deploy. |
| `version` | `string` | **Yes** | String (e.g., `"15"`, `"8.0"`) | Version tag for the database image. |
| `storageSize` | `string` | **Yes** | Quantity (e.g., `"5Gi"`) | Amount of persistent storage to allocate. |

---

## 🚀 Quick Start

### Prerequisites

- **Go**: `v1.24+`
- **Docker**: `v17.03+` or container runtime
- **kubectl**: `v1.11.3+`
- **Kubernetes Cluster**: Local cluster (`kind`, `minikube`) or cloud cluster (GKE, EKS, AKS)

### 1. Local Development (Run against live cluster)

```bash
# 1. Install Custom Resource Definitions (CRDs) into cluster
make install

# 2. Run the controller locally
make run

# 3. In another terminal, apply a sample Database resource
kubectl apply -f config/samples/databases_v1alpha1_database.yaml

# 4. Verify resources
kubectl get databases
kubectl get statefulsets
kubectl get services
kubectl get secrets
```

### 2. Deploy Controller to Cluster

```bash
# Set your container image registry tag
export IMG=your-registry/database-operator:v1.0.0

# Build and push docker image
make docker-build docker-push IMG=$IMG

# Deploy controller manager to cluster
make deploy IMG=$IMG
```

---

## 🧪 Testing & Verification

### Run Unit & Integration Tests

The test suite runs against an isolated, embedded Kubernetes API server and `etcd` (`setup-envtest`):

```bash
make test
```

### Run Linter & Formatter

Auto-fixes style, formatting, and linting rules using `golangci-lint`:

```bash
make lint-fix
```

### Code & Manifest Generation

Regenerates OpenAPI v3 CRD YAML manifests and Go DeepCopy methods after modifying `*_types.go` or markers:

```bash
make manifests generate
```

---

## 📁 Directory Structure

```text
├── api/v1alpha1/              # API schemas and CRD definitions
│   └── database_types.go      # Spec, Status, and Kubebuilder annotations
├── internal/controller/       # Reconciliation logic
│   ├── database_controller.go # Reconcile loop & status management
│   ├── database_resources.go  # Manifest builders (Secret, StatefulSet, Service)
│   └── database_controller_test.go # Ginkgo & Gomega test suite
├── config/                    # Kustomize manifests
│   ├── crd/bases/             # Generated CRD YAML manifests
│   ├── rbac/                  # Controller ClusterRole and Bindings
│   └── samples/               # Example Database custom resources
├── cmd/main.go                # Controller Manager entry point
├── Makefile                   # Build, test, and deployment automation targets
└── PROJECT                    # Kubebuilder project metadata
```

---

## 🧹 Cleanup

To remove deployed resources and CRDs from your cluster:

```bash
# Delete custom resources
kubectl delete -f config/samples/databases_v1alpha1_database.yaml

# Uninstall CRDs
make uninstall

# Undeploy controller manager
make undeploy
```

---

## 📄 License

Copyright 2026. Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for details.
