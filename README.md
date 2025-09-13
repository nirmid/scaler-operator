# Scaler Operator

A Kubernetes operator to automatically scale Deployments based on custom metrics fetched from a monitoring endpoint (e.g., NATS JetStream).

---

## Prerequisites

Before you begin, ensure you have the following tools installed:

- Go (version 1.25+)
- Docker (and ensure it is running)
- kubectl
- make
- A local Kubernetes cluster, such as kind or minikube

---

## End-to-End Testing on a Local Cluster

This guide walks through deploying the operator, a sample application, and a mock metrics server to a local kind cluster to test the scaling logic in real-time.

### 1. Create a Local Cluster

```bash
kind create cluster --name dev-cluster
```

### 2. Build and Deploy the Mock Server

a.To simulate a real metrics source, we deploy a mock server that serves a controllable queue length.

```bash
docker build -t mock-nats-server:latest -f test/e2e/mock-server/Dockerfile ./test/e2e/mock-server
```

b.Load the Image into Your Cluster

```bash
kind load docker-image mock-nats-server:latest --name dev-cluster
```

c.Deploy the Mock Server to Kubernetes

```bash
kubectl apply -f test/assets/mock-server-deploy.yaml
```

### 3. Build and Deploy the Scaler Operator

a.Build and Load the Operator Image

```bash
make docker-build IMG=scaler-operator:1.2.0
kind load docker-image scaler-operator:1.2.0 --name dev-cluster
```

b. Deploy the Operator Manifests
```bash
make deploy IMG=scaler-operator:1.2.0
```

### 4. Deploy the Sample Application and ScalingRule

a. Deploy Nginx

```bash
kubectl apply -f test/assets/nginx-deploy.yaml
```

b. Apply the ScalingRule

```bash
kubectl apply -f config/samples/scaler_v1_scalingrule.yaml
```

Note: Ensure the `natsMonitoringURL` in the sample manifest is `http://mock-nats-server.default.svc.cluster.local:8080` and the `subject` is `test-subject`.

## 5. Observe and Trigger Scaling

For the best experience, open three separate terminal windows.

**Terminal 1 (Operator Logs):**

```bash
kubectl logs -f -n scaler-operator-system -l control-plane=controller-manager
```

**Terminal 2 (Mock Server Logs):**

```bash
kubectl logs -f -l app=mock-nats-server
```

**Terminal 3 (Nginx Replicas):**

```bash
kubectl get deployment nginx-deployment -w
```

a. Trigger a Scale-Up

Set the queue length to a value higher than the scaleUpThreshold (50):

```bash
kubectl set env deployment/mock-nats-server QUEUE_LENGTH=100
```

b. Trigger a Scale-Down

Set the queue length back to a low value:

```bash
kubectl set env deployment/mock-nats-server QUEUE_LENGTH=5
```

## 6. Test the Custom API Endpoint

The operator exposes a custom endpoint to view the scaling history.

a. Start Port Forwarding

In a new terminal, connect your local machine to the operator's service:

```bash
kubectl port-forward -n scaler-operator-system svc/scaler-operator-controller-manager-service 8686:8686
```

b.Query the Endpoint

In another new terminal, use curl to get the event history:

```bash
curl http://localhost:8686/scaling-events
```

## 7. Test the Custom API Endpoint

When you are finished, delete the kind cluster:

```bash
kind delete cluster --name dev-cluster
```

## 8. Running Automated Tests (envtest)

The project also includes a suite of envtest-based integration tests.

#### Docker-Based Test Execution

```bash
docker build -t scaler-operator-test -f Dockerfile.test .
docker run --rm scaler-operator-test
```

#### Local Test Execution

```bash
make test
```