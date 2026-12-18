#!/bin/bash
# Creates a k3d cluster for the integration tests and writes its kubeconfig.
#
# Inputs (env):
#   CLUSTER_NAME  name of the k3d cluster
#   K3S_VERSION   k3s image tag, such as v1.35.12-k3s1
#   KUBECONFIG_OUT  path the cluster's kubeconfig is written to

set -euo pipefail

if [ -z "${CLUSTER_NAME:-}" ]; then
  echo "CLUSTER_NAME must be specified when setting up a cluster"
  exit 1
fi

if [ -z "${K3S_VERSION:-}" ]; then
  echo "K3S_VERSION must be specified when setting up a cluster, use 'k3d version list k3s' to find valid versions"
  exit 1
fi

if [ -z "${KUBECONFIG_OUT:-}" ]; then
  echo "KUBECONFIG_OUT must be specified when setting up a cluster"
  exit 1
fi

# waits until every node has registered and is Ready
wait_for_nodes() {
  local timeout=120
  local start_time
  start_time=$(date +%s)
  echo "wait until all agents are ready"
  while :; do
    if [ $(( $(date +%s) - start_time )) -ge "$timeout" ]; then
      echo "Timeout reached, exiting..."
      kubectl get nodes -o wide || true
      exit 1
    fi

    local statuses
    statuses=$(kubectl get nodes --no-headers 2>/dev/null | awk '{ print $2 }' || true)
    if [ -n "$statuses" ] && ! grep -qv '^Ready$' <<< "$statuses"; then
      break
    fi
    sleep 1
  done
}

k3d cluster delete "$CLUSTER_NAME" || true
k3d cluster create "$CLUSTER_NAME" --image "docker.io/rancher/k3s:${K3S_VERSION}"

kubectl config use-context "k3d-${CLUSTER_NAME}"

wait_for_nodes

echo "$CLUSTER_NAME ready"

kubectl cluster-info --context "k3d-${CLUSTER_NAME}"
kubectl get nodes -o wide

k3d kubeconfig get "$CLUSTER_NAME" > "$KUBECONFIG_OUT"
echo "kubeconfig written to $KUBECONFIG_OUT"
