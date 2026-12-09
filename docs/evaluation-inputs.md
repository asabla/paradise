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
