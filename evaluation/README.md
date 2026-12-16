# Recorded evaluation artifacts

Reports here describe the exact source and binary hashes within each report.
They are historical evidence, not the current quality gate. New build tooling
changes those hashes; do not rewrite old successful reports to imply a new run.

Run `nix develop --command just ci` for the current quality gate. Real Cortex
integration is opt-in through the same gate; real-model evaluation is a separate
explicit experiment. Neither routine CI nor packaging sends source data to an
external model. Original private logs and captured payloads stay under ignored
`.experiment/`, never in this directory.
