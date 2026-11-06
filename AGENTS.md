# AnandFactory CLI — Agent Guide

Binary: `anandfactory` (deployed to `/opt/anandfactory/bin/anandfactory` on triassic-4)

## Quick start

```bash
# Configure once
anandfactory configure --url https://platform.anandfactory.com --token <org_token>

# Or use env vars
export OMI_FCT_URL=https://platform.anandfactory.com
export OMI_FCT_TOKEN=<org_token>
```

## Agent conventions

- Always pass `--json` for machine-readable output. Breadcrumbs only appear on stderr in human mode.
- Use `--dry-run` on mutations to validate before executing.
- Use `anandfactory schema` to discover all commands, params, and types at runtime.
- Use `anandfactory schema <command>` for a single command's schema (e.g., `anandfactory schema stations build`).

## Common workflows

### Set up a new product → revision → phase → station → build

```bash
anandfactory products create "My Product" --json
anandfactory revisions create <product_id> "Rev A" --json
anandfactory phases create <revision_id> "FCT" '<build_cmd>' repo_url=<url> repo_ref=main --json
anandfactory releases create <phase_id> v1.0.0 build_ref=main --json
anandfactory releases update <release_id> status=published --json
anandfactory stations create <product_id> <revision_id> <phase_id> "Location" "Operator" --json
anandfactory stations build <station_id> darwin-arm64 --json
anandfactory stations download <station_id> darwin-arm64 ./output.zip
```

### Build all platforms at once

```bash
anandfactory stations build <station_id> all --json
```

### Check permissions

```bash
anandfactory station-access list <station_id> --json
anandfactory access list <product_id> --json
```

## Build targets

`linux-amd64`, `linux-arm64`, `windows-386`, `windows-amd64`, `windows-arm64`, `darwin-amd64`, `darwin-arm64`, `all`

## Token types

| Prefix | Scope | Use for |
|--------|-------|---------|
| `pa_`  | Platform admin | Full access to all orgs/stations |
| (none) | Org | Product/station CRUD scoped to the org |
| `st_`  | Station | Upload test results only |

## Invariants

- Mutations require org or platform admin tokens. Station tokens (`st_`) are upload-only.
- Releases must be `status=published` before builds use them. Draft releases are ignored by the builder.
- Downloads are served as zip files.
- The build command holds a mutex — only one build runs at a time server-side.
- Build target defaults to `linux-amd64` if omitted.
