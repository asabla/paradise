# Explore a project run

Open **Run explorer** from the project catalog and enter the run ID returned by invocation. The table shows retained runtime, sandbox and inference intervals. Filter the current page by source or follow the next page. Expand the identifiers to correlate the run with its session, deployment and release. An empty observation page can result from sampling, expiry or erasure.

The evaluation section shows owner-consented feedback, its revision, the configured latency baseline and the result of the duration check. Withdrawal or expiry of the root observation hides that result. The portal never uses a partial observation list as proof that a run completed.

After installing the trace inspection and feedback migrations, apply `config/evaluation/run-page-v1.sql` as the project database owner with the same `project_name`, `project_database` and restricted `reader_role` as trace inspection. Start `paradise-api --portal --portal-run-project alpha --portal-run-reader /run/project/trace-reader` with the project's usual identity and policy configuration. The page uses the verified caller's project run grant, recorded run ownership and audited database read.

When the API also enables workspace requests, a retained run with a session ID shows its owner's workspace. The page distinguishes the requested state from the last observed phase. Stop and resume show the session ID for confirmation and submit the observed workspace UID and resource version through the audited project API. Refresh a stale workspace before confirming a new change.

Use `paradise evaluation --config CONTEXT_FILE RUN_UUID` for the machine-readable view. The API returns the owner-consented baseline, scorer, verdict, threshold, revision and pass result, or a null evaluation when no permitted result remains. The read uses the same project and run-owner checks and records an inspection.
