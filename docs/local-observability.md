# Synthetic telemetry on the local cluster

Start the checkout-owned cluster with `./scripts/local up`, then install Helm
v4.3.3 and run `./scripts/local-observability` on Linux. The install uses the
checkout kubeconfig. It creates internal services in `paradise-telemetry` and
installs cert-manager and the ClickHouse operator in their own namespaces.
Allow space for the chart images and persistent volumes. The install may be
retried. Helm preserves the chart-generated database and application secrets.

The collector accepts synthetic OTLP/HTTP on port 4318. It sends metrics to
Prometheus, logs to Loki and spans to Tempo and the local Langfuse project.
Langfuse uses PostgreSQL, Valkey, ClickHouse with Keeper, and SeaweedFS. All
destinations run inside the cluster. Grafana provisions data sources for the
three signal stores and the **Paradise telemetry** dashboard. The collector
alert fires after Prometheus observes 15 seconds of failed scrapes.

```sh
export KUBECONFIG="$PWD/.paradise-local/kubeconfig"
kubectl -n paradise-telemetry port-forward svc/grafana 3001:80
# In another terminal with the same KUBECONFIG
kubectl -n paradise-telemetry port-forward svc/langfuse-web 3000:3000
```

Open Grafana at `http://localhost:3001`. Its generated credentials are in the
`admin-user` and `admin-password` keys of the `grafana` Secret. Langfuse at
`http://localhost:3000` uses the developer account from the
`LANGFUSE_INIT_USER_EMAIL` and `LANGFUSE_INIT_USER_PASSWORD` keys of
`langfuse-local-project`. Keep decoded values private. Kubernetes access to
these namespaces is local administrative access.

Run `./scripts/test-observability` for the acceptance test. It creates a
separate cluster from the current commit, checks the same synthetic trace in
Tempo and Langfuse, reads the log and metric from their stores, interrupts the
collector, verifies the alert and repeats ingestion after recovery. Teardown
removes its cluster and storage. Use `./scripts/local down` to remove the
interactive cluster and its data.

This single-replica installation is for synthetic data. Production telemetry
requires the access, redaction and retention decisions tracked in #51.
