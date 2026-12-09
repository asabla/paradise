# Reproducible evaluation inputs

A v1 evaluation bundle contains the digest-pinned candidate and five versioned
inputs in one JSON file. The dataset gives each case a unique ID, an input and
expected behavior. The rubric holds the scoring criteria. The evaluator
identifies its implementation or review procedure and its kind (`code`,
`human` or `model`). Model configuration and the execution environment are
separate inputs. Pin any external artifacts referenced by a definition.
Use synthetic cases in public bundles and keep credentials outside the file.

```sh
paradise eval-inputs examples/evaluation/weekday.json
```

The command reads up to 16 MiB locally. Its receipt records the candidate, case
count, evaluator kind, version and SHA-256 digest of each input, and the digest
of the complete file. It omits case content, expected answers and model
settings. Replaying the same bytes yields the same receipt. An edit within an
input changes its digest even if its version label stays the same. Whitespace
outside the five JSON values changes only the complete file digest. Preserve
the original bundle together with its receipt for replay.

This command identifies declared inputs. A runner records observations, actual
execution conditions and evaluator outcomes separately.

## Replay recorded observations

```sh
paradise eval-replay examples/evaluation/weekday.json examples/evaluation/weekday-observations.json
```

The example produces a pass for Monday and a rubric failure for the Friday
case. The built-in code evaluator accepts the `string-equality` operation
and `exact-string` rubric. Replaying a captured output performs an exact
comparison with the expected JSON string. A missing output is unknown.
A recorded `candidate_error` or `evaluator_error` produces an execution
error. The report retains the input receipt and observation file digest and
orders its results by dataset case. There is no aggregate release threshold.

For a human or model evaluator, an observed output remains unknown until a
judgment is present. A judgment carries its source, verdict, case, exact
bundle and output digests and a SHA-256 reference to the retained review
evidence. The report preserves that attribution and the distinction between
computed and imported results. The local reader checks the bindings. The
system importing an external verdict must authenticate its source and verify
the referenced evidence before treating the result as promotion evidence.
