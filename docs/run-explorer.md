# Explore a project run

Open **Run explorer** from the project catalog and enter the run ID returned by invocation. The table shows retained runtime, sandbox and inference intervals. Filter the current page by source or follow the next page. Expand the identifiers to correlate the run with its session, deployment and release. An empty observation page can result from sampling, expiry or erasure.

The evaluation section shows owner-consented feedback, its revision, the configured latency baseline and the result of the duration check. Withdrawal or expiry of the root observation hides that result. The portal never uses a partial observation list as proof that a run completed.

After installing the trace inspection and feedback migrations, apply `config/evaluation/run-page-v1.sql` as the project database owner with the same `project_name`, `project_database` and restricted `reader_role` as trace inspection. Start `paradise-api --portal --portal-run-project alpha --portal-run-reader /run/project/trace-reader` with the project's usual identity and policy configuration. The page uses the verified caller's project run grant, recorded run ownership and audited database read.
