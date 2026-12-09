"""Exercise the synthetic observability installation in a disposable test cluster."""
import base64
import contextlib
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request

KUBECTL = ["kubectl", "-n", "paradise-telemetry"]


def kubectl(*args):
    return subprocess.check_output(KUBECTL + list(args), text=True)


@contextlib.contextmanager
def forward(service, port):
    # Kubernetes selects a free loopback port and reports it once ready.
    proc = subprocess.Popen(
        KUBECTL + ["port-forward", "--address", "127.0.0.1", "svc/" + service, ":" + str(port)],
        stdout=subprocess.PIPE, text=True,
    )
    try:
        line = proc.stdout.readline()
        match = re.match(r"Forwarding from 127\.0\.0\.1:(\d+) ->", line)
        if not match:
            raise RuntimeError(f"Port forward to {service} failed")
        yield "http://127.0.0.1:" + match[1]
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        proc.stdout.close()


def api(url, data=None, authorization=None):
    headers = {"Accept": "application/json"}
    if authorization:
        headers["Authorization"] = authorization
    if data is not None:
        data = json.dumps(data).encode()
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers)
    with urllib.request.urlopen(req, timeout=8) as response:
        return json.load(response)


def eventually(label, check):
    deadline = time.monotonic() + 180
    last_error = "condition was false"
    while time.monotonic() < deadline:
        try:
            if check():
                print(label, flush=True)
                return
        except (urllib.error.URLError, TimeoutError) as error:
            last_error = str(error)
        time.sleep(2)
    raise RuntimeError(f"{label}: {last_error}")


def emit(collector):
    trace_id, span_id = secrets.token_hex(16), secrets.token_hex(8)
    now = time.time_ns()
    name = "paradise-probe"
    resource = {"attributes": [{"key": "service.name", "value": {"stringValue": name}}]}
    scope = {"name": name}
    metric = {"name": "paradise_probe", "gauge": {"dataPoints": [
        {"timeUnixNano": str(now), "asInt": "1"}]}}
    record = {"timeUnixNano": str(now), "traceId": trace_id, "spanId": span_id,
              "body": {"stringValue": "Synthetic probe " + trace_id}}
    span = {"name": name, "traceId": trace_id, "spanId": span_id, "kind": 2,
            "startTimeUnixNano": str(now - 1000000), "endTimeUnixNano": str(now)}
    for path, group, bucket, items, item in [
        ("metrics", "resourceMetrics", "scopeMetrics", "metrics", metric),
        ("logs", "resourceLogs", "scopeLogs", "logRecords", record),
        ("traces", "resourceSpans", "scopeSpans", "spans", span),
    ]:
        result = api(collector + "/v1/" + path,
                     {group: [{"resource": resource, bucket: [{"scope": scope, items: [item]}]}]})
        if any(result.get("partialSuccess", {}).values()):
            raise RuntimeError(f"Collector rejected {path} data")
    return trace_id, span_id, now


def bound_spans(collector):
    trace = secrets.token_hex(16)
    runtime_span, sandbox_span = secrets.token_hex(8), secrets.token_hex(8)
    spans = json.loads(subprocess.check_output(
        ["go", "run", "./quality/trace-conformance", trace, runtime_span, sandbox_span], text=True))
    resource = {"attributes": [{"key": "service.name", "value": {"stringValue": "paradise-conformance"}}]}
    result = api(collector + "/v1/traces", {"resourceSpans": [{"resource": resource, "scopeSpans": [
        {"scope": {"name": "paradise.telemetry", "version": "1"}, "spans": spans}]}]})
    if any(result.get("partialSuccess", {}).values()):
        raise RuntimeError("Collector rejected platform-bound spans")
    return trace, spans


def id_matches(value, expected):
    # Tempo revisions expose identifiers as hexadecimal or protobuf JSON bytes.
    return value in (expected, base64.b64encode(bytes.fromhex(expected)).decode())


def correlated(tempo, trace, expected):
    batches = api(tempo + "/api/traces/" + trace)
    spans = [span for batch in batches.get("batches", batches.get("resourceSpans", []))
             for scope in batch.get("scopeSpans", []) for span in scope["spans"]]
    if len(spans) != len(expected):
        return False
    for original in expected:
        actual = next((span for span in spans if span["name"] == original["name"]), {})
        attributes = {a["key"]: a["value"]["stringValue"] for a in actual.get("attributes", [])}
        if any(attributes.get(a["key"]) != a["value"]["stringValue"] for a in original["attributes"]):
            return False
        if not id_matches(actual.get("spanId"), original["spanId"]) or not id_matches(actual.get("traceId"), trace):
            return False
        if original.get("parentSpanId") and not id_matches(actual.get("parentSpanId"), original["parentSpanId"]):
            return False
    return True


def main():
    directory = os.environ.get("PARADISE_OBSERVABILITY_CHECKOUT")
    if not directory or Path(directory).resolve() != Path(__file__).resolve().parents[2]:
        raise SystemExit("Use ./scripts/test-observability to provision a disposable cluster")
    state = Path(directory) / ".paradise-local"
    owner = (state / "id").read_text().strip()
    if not re.fullmatch(r"[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}", owner):
        raise SystemExit("Invalid checkout ID")
    KUBECTL.extend(["--kubeconfig", str(state / "kubeconfig"), "--context", "k3d-paradise-" + owner[:8]])
    with contextlib.ExitStack() as stack:
        prom = stack.enter_context(forward("prometheus", 80))
        loki = stack.enter_context(forward("loki", 3100))
        tempo = stack.enter_context(forward("tempo", 3200))
        langfuse = stack.enter_context(forward("langfuse-web", 3000))
        grafana = stack.enter_context(forward("grafana", 80))
        keys = json.loads(kubectl("get", "secret", "grafana", "-o", "json"))["data"]
        admin = b":".join(base64.b64decode(keys[k]) for k in ("admin-user", "admin-password"))
        admin_auth = "Basic " + base64.b64encode(admin).decode()
        auth = base64.b64decode(json.loads(kubectl("get", "secret", "langfuse-probe-auth",
                                                   "-o", "json"))["data"]["authorization"]).decode()
        eventually("Grafana dashboard provisioned", lambda: api(
            grafana + "/api/dashboards/uid/paradise-health", authorization=admin_auth
        )["dashboard"]["title"] == "Paradise telemetry")
        eventually("Langfuse ready", lambda: api(langfuse + "/api/public/health")["status"] == "OK")

        def query(expr):
            return api(prom + "/api/v1/query?" + urllib.parse.urlencode({"query": expr}))["data"]["result"]

        def signals():
            with forward("collector", 4318) as collector:
                trace, span, now = emit(collector)
                bound_trace, expected = bound_spans(collector)
            eventually("Bound runtime and sandbox spans in Tempo", lambda: correlated(tempo, bound_trace, expected))
            eventually("Fresh metric in Prometheus", lambda: any(
                float(row["value"][1]) >= now / 1e9 - 0.001
                for row in query("timestamp(paradise_probe)")))
            expr = '{service_name="paradise-probe"} |= "' + trace + '"'
            eventually("Correlated log in Loki", lambda: api(
                loki + "/loki/api/v1/query_range?" + urllib.parse.urlencode({"query": expr})
            )["data"]["result"])
            eventually("Trace in Tempo", lambda: "paradise-probe" in json.dumps(api(
                tempo + "/api/traces/" + trace)))
            # Langfuse v4 persists OTLP spans in its observations table.
            params = urllib.parse.urlencode({"traceId": trace, "fields": "basic"})
            eventually("Trace in Langfuse project", lambda: any(
                row["traceId"] == trace and row["id"] == span and row["name"] == "paradise-probe"
                for row in api(langfuse + "/api/public/v2/observations?" + params, authorization=auth)["data"]
            ))

        def healthy():
            return query('up{job="paradise-collector"} == 1') and not query(
                'ALERTS{alertname="ParadiseCollectorUnavailable"}')

        signals()
        eventually("Collector healthy before interruption", healthy)
        kubectl("scale", "deployment/collector", "--replicas=0")
        try:
            eventually("Collector outage alert fired", lambda: query('up{job="paradise-collector"} == 0')
                       and query('ALERTS{alertname="ParadiseCollectorUnavailable",alertstate="firing"}'))
        finally:
            kubectl("scale", "deployment/collector", "--replicas=1")
            kubectl("rollout", "status", "deployment/collector", "--timeout=3m")
        signals()
        eventually("Collector alert cleared", healthy)


if __name__ == "__main__":
    main()
