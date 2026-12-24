# Blustone Fixture World

A Go game server for testing the Blustone 2.8.0.1 client, build 28010.
Each test player has a consistent SQLite save. A reward earned in one
request can be equipped, spent or inspected in the next.

[Setup](docs/setup.md) · [Diagnostics](docs/diagnostics.md) · [Platform-V integration](docs/production/integrated.md) · [License](LICENSE)

## What you can test

Follow a new player through the opening tutorial, inspect Village screens
and exercise progression, inventory, combat and reward flows. Guilds,
opponents and competitive modes are simulations. There is no live billing.

World handles 226 game routes and three mixed routes from the 280-operation
[online services guide](https://github.com/The-Blustone-Revival-Project/Online-Services).
Platform-V and Transport own the remaining routes. The catalog records
ownership. Client behavior still needs to be verified for individual flows.

## Start here

With Go 1.27.4, run these commands from the repository root.

```sh
go test -v ./...
go vet ./...
go build ./cmd/fixture-world
```

Gameplay tests report a skip when the local reference directory is absent.
To run the full suite or start a server, [generate reference data](docs/setup.md#generate-reference-data).
The client, resource packs, generated tables, credentials and player saves
are excluded from this repository.

| Goal | Guide |
| --- | --- |
| Test a disposable guest on your PC | [Run the isolated lab](docs/setup.md#run-the-isolated-lab) |
| Connect to existing services | [Configure the integrated pilot](docs/production/integrated.md) |
| Investigate a failed startup | [Inspect manifest attempts and game responses](docs/diagnostics.md) |

## How it works

Transport authenticates and decodes requests. World checks the player's
credentials with Platform-V and applies each mutation to a private copy
of the save. Inventory and progression checks run before commit. A failed
operation rolls back the entire mutation.

Both `/reslist_28010.list` and `/reslist_1634804.list` serve build 28010 with zero packages. Other
manifest names return 404. The diagnostic log records each attempt that
reaches World, including retries.

| Directory | Purpose |
| --- | --- |
| [cmd/fixture-world](cmd/fixture-world) | Startup, listeners and health checks |
| [internal/world](internal/world) | Game rules, SQLite saves and service clients |
| [internal/content](internal/content) | Resource manifest and sample Village pages |
| [internal/diagnostics](internal/diagnostics) | HTTP and game result reporting |
| [internal/mailgrant](internal/mailgrant) | Idempotent reward delivery |
| [integration/pv](integration/pv) | Guest lab extensions applied inside the lab image |
| [analytics](analytics) | Optional Alloy collector and Grafana dashboard |

## License

The authored software uses the [GNU General Public License, version 3 only](LICENSE)
(`GPL-3.0-only`). See [Notices](NOTICE.md) for attribution and third-party material.
