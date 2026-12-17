# Golden harness

This gate locks the Meta v27.0 invariant ids. It does not call a model, score revenue, or send a conversion.

`cases.json` lists dotted paths that must stay present in `contracts/validators/meta_v27.json`, with the value genesis expects. `gate.py` fails when a path is missing or the value drifts.

Run:

```bash
python3 evals/golden_harness/gate.py
```

Model-quality samples wait for an explicit GO. Until then the gate is a contract fixture, and a green run means the invariants still match this file.
