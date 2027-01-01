# AnandFactory CLI

Command-line tool for the [AnandFactory](https://platform.anandfactory.com) device lifecycle platform. Manage products, releases, stations, devices, storage, and media — plus built-in verification and inspection.

## Install

Download a pre-built binary from [Releases](https://github.com/ANandFactory/anandfactory-cli/releases):

| Platform | Binary |
|----------|--------|
| Linux (amd64) | `anandfactory-linux-amd64` |
| macOS (arm64) | `anandfactory-darwin-arm64` |
| Windows (amd64) | `anandfactory-windows-amd64.exe` |

Or build from source:

```bash
make build       # linux/amd64
make build-mac   # darwin/arm64
make build-all   # all platforms
```

## Setup

```bash
export ANANDFACTORY_URL=https://platform.anandfactory.com
export ANANDFACTORY_TOKEN=your-token

# Or pass inline
anandfactory --url https://platform.anandfactory.com --token your-token whoami
```

## Commands

### Platform operations

```bash
anandfactory whoami                          # Show current identity
anandfactory products list                   # List products
anandfactory products create --name "My Product"
anandfactory revisions list --product ID
anandfactory releases create --product ID --revision ID --build-ref v1.0.0
anandfactory stations list
anandfactory devices list
anandfactory orgs list
```

### Storage

```bash
anandfactory orgs storage get ORG_ID         # Show org storage config
anandfactory orgs storage set ORG_ID ...     # Configure org storage
anandfactory orgs storage test ORG_ID        # Test connection
anandfactory orgs storage migrate ORG_ID     # Migrate objects to org storage
```

### Media

```bash
anandfactory services media stream ...       # Stream media to vault
anandfactory services media playback ...     # HLS playback test
anandfactory services media recordings ...   # List recordings
anandfactory services media shares list ...  # List shares
```

### Verify (end-to-end tests)

```bash
anandfactory verify media                    # All media scenarios (52 checks)
anandfactory verify storage                  # Storage scenarios
anandfactory verify platform                 # Platform API scenarios
anandfactory verify all                      # Everything
```

### Inspect (monitoring)

```bash
anandfactory inspect summary                 # Traffic + latency + errors
anandfactory inspect daily                   # Daily health report
anandfactory inspect health                  # Service health
anandfactory inspect host                    # CPU / mem / disk
anandfactory inspect pg                      # PG connections / locks
```

## Build & test

```bash
make check     # vet + test
make fmt       # gofmt
```

## Release

```bash
make release V=v0.2.0   # build-all → tag → GitHub Release with binaries
```

## License

Proprietary. Copyright AnandFactory.
