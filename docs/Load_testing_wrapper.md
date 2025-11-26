# `run_k6.ps1` – k6 wrapper for `.env` variables

`run_k6.ps1` is a small PowerShell wrapper used to run k6 load tests while automatically loading environment variables from the root `.env` file.

This is needed because the k6 scripts live in the `load_testing` subfolder, and when you run k6 directly from there it does **not** automatically pick up the `.env` file in the project root. The wrapper script:

- Reads `.env` from the project root.
- Sets each entry as an environment variable for the current process.
- Invokes `k6 run` with the script and any extra flags you pass.

## Prerequisites

- k6 installed and available on your `PATH`.
- A `.env` file in the project root (same folder as `run_k6.ps1`).
- PowerShell (the script is a `.ps1` file).

## How to run load tests

Always run your k6 load tests via the wrapper script from the project root, and specify which k6 script you want to run, for example:

- Basic usage:
  - `./run_k6.ps1 load_testing/script.js`

- With additional k6 options (e.g. VUs, duration):
  - `./run_k6.ps1 load_testing/script.js --vus 20 --duration 1m`

The script will:

1. Read the `.env` file in the root.
2. Export the variables into the environment.
3. Run `k6 run` with the selected script (e.g. `load_testing/script.js`) and any extra flags.

If you try to run `k6` directly inside `load_testing` (e.g. `cd load_testing && k6 run script.js`), the `.env` file in the project root will *not* be loaded, which is why this wrapper is required.

