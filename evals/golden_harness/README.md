# Golden harness

`cases.json` locks Meta v27.0 invariant ids. `behavior_cases.json` locks receipt fixtures, duplicate suppression, future-intent rejection, confidence bands, the AOV gate, PHI stripping, case-sensitive click ids, the ref token, and fallback matching.

The gate fails when precision on the labeled dispatch set is below 98.5%, when a duplicate receipt dispatches, when a future-intent phrase dispatches, or when PHI remains in CAPI custom parameters. It does not call a live model.

```bash
python3 evals/golden_harness/gate.py
```
