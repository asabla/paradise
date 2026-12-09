# Deep Agents whole-session profile

This offline application runs the native Deep Agents model loop and its read-only document tool inside one OpenShell workload. It reads a UTF-8 document of up to 8 KiB at `/sandbox/document.txt` and returns its SHA-256 digest. The agent also reads the prior completed digest on later turns. The project workspace PVC holds the versioned checkpoint across suspension. Repeated reads of the same document preserve the completed revision. Each invocation locks that workspace's checkpoint and publishes the completed turn by atomic replacement.

Build the image from the locked Deep Agents dependencies as shown in `integration/sandbox/whole-session`. Pin the published digest as the project sandbox worker's `--image`. Authorize an individual workspace through the project API. The existing document tool invokes the fixed `/usr/local/bin/paradise-document` program and verifies the run owner and workspace. The workload requires no provider token, database credentials, Kubernetes credentials or outbound traffic.

Set `PARADISE_TEST_WHOLE_SESSION=1` when running `scripts/test-openshell-gateway` to exercise two different documents across a stopped and resumed workspace. The test reads the persisted turn count and previous digest directly from the resumed workload.
