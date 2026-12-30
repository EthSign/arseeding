## Arseeding
Arseeding has been handed over to the [Permadao community](https://permadao.com) for development and maintenance.    
To obtain the latest code, please visit [repo](https://github.com/permadao/arseeding).

**English** · [简体中文](README.zh-CN.md)

---

## EthSign/arseeding developer guide

Arseeding is an Arweave gateway and bundler written in Go. It accepts signed Arweave transactions and data chunks, and can bundle multiple ANS-104 data items into a single Arweave transaction. Applications can retrieve content by ID, track payments and on-chain confirmations, and serve sites through manifests and ArNS.

This guide covers the [server](cmd/main.go) and [HTTP routes](api.go) in this repository. The Go module retains the path `github.com/everFinance/arseeding`. Import the [Go SDK](sdk/) as `github.com/everFinance/arseeding/sdk`.

### Run locally

Install Go, Make, and a C compiler. [go.mod](go.mod) declares Go 1.22.5 and specifies the Go 1.22.8 toolchain. This setup uses SQLite and BoltDB, so you can run it without MySQL. The SQLite driver requires CGO.

Check that ports `8080`, `18080`, and `9000` are available. If any are in use, follow the Docker instructions below.

1. Build the server from the repository root. [`make`](Makefile) runs `go mod tidy` before compiling `./cmd`, which may update `go.mod`.

   ```sh
   CGO_ENABLED=1 make
   ```

2. Use a dedicated Arweave test wallet. The example below loads a JWK file. If your environment already supplies the wallet as `KEY_JSON`, omit the `KEY_PATH` line. At startup, the server loads the wallet, migrates the database, connects to everPay, and fetches network information, prices, and a transaction anchor from Arweave.

   ```sh
   KEY_PATH="$HOME/.config/arseeding/bundler-keyfile.json" \
   USE_SQLITE=true \
   PORT=:8080 \
   ./build/arseeding
   ```

3. Run these read-only checks in a second terminal. The first response should contain `"Name":"Arseeding"`. The next two return the bundler's public address and the current fee table. Press `Ctrl+C` in the first terminal to stop the server.

   ```sh
   base=http://127.0.0.1:8080
   curl -fsS "$base/"
   curl -fsS "$base/bundle/bundler"
   curl -fsS "$base/bundle/fees"
   ```

> By default, `AR_NODE` points to the public Arweave gateway and `PAY` points to the everPay development environment. Background jobs automatically process eligible orders. Bundling can spend AR from the wallet. Use isolated test data and keep sensitive material such as unencrypted contracts and private keys out of uploads.

#### Run with Docker and KEY_JSON

Have your secret manager set `KEY_JSON` to the full private JWK as raw JSON. The server reads it in memory without creating a wallet file. The `-e KEY_JSON` option passes the exported value to the container without putting the key in the command line. Anyone with access to the container environment can read it. Keep the value out of logs, source control, and images.

Changing `PORT` also changes the debug port. The metrics port stays fixed at `9000`. To avoid conflicts, keep the defaults inside the container and publish only the API on an available local port. The [Dockerfile](Dockerfile) builds the Go binary in a separate stage. [The build context](.dockerignore) excludes local data, tests, and example configurations.

```sh
docker build -t arseeding:local .
docker run --rm -p 127.0.0.1:8573:8080 \
  -e USE_SQLITE=true -e KEY_JSON \
  -v arseeding-data:/app/data \
  arseeding:local
```

Set `base` to `http://127.0.0.1:8573` for the checks above. Verify that `/bundle/bundler` returns the expected wallet address before submitting any data. The `arseeding-data` volume retains the databases after the container exits.

To keep using a mounted wallet, replace `-e KEY_JSON` with `-e KEY_PATH=/bundler.json` and add `--mount "type=bind,src=$HOME/.config/arseeding/bundler-keyfile.json,dst=/bundler.json,readonly"`. The source file must already exist.

#### Publish a version to GHCR

Releases of this fork start at **`2.0.0`** and follow [Semantic Versioning (SemVer)](https://semver.org/spec/v2.0.0.html). In `MAJOR.MINOR.PATCH`, increment the major version for breaking API changes, the minor version for backward-compatible features, and the patch version for backward-compatible fixes.

The [release workflow](.github/workflows/ghcr.yml) runs only on manual dispatch. After the workflow reaches the default branch, open **Actions → Publish image to GHCR → Run workflow**. Select the branch to build and enter a version such as `2.0.0` without a leading `v`. Use a version such as `2.0.0-rc.1` for a prerelease.

For `2.0.0`, the run appears as **Release 2.0.0** and performs these steps in order.

1. Validate the version and stop if Git tag `v2.0.0` already exists.
2. Build the selected commit for `linux/amd64` and push only `ghcr.io/ethsign/arseeding:2.0.0`. The workflow leaves `latest` and branch tags unchanged.
3. Create Git tag `v2.0.0` on the same commit and publish a GitHub Release with the image digest and [automatically generated release notes](https://docs.github.com/en/repositories/releasing-projects-on-github/automatically-generated-release-notes). The changelog lives in the release, so publishing creates no extra source commit.

The workflow uses `GITHUB_TOKEN`. The build job needs `packages: write` and `contents: read`. The release job needs `contents: write`. If only the release job fails, rerun the failed job to reuse the published image. The separate [Drone pipeline](.drone.yml) also listens for Git tags if enabled.

To run a published version, skip the local build and substitute `ghcr.io/ethsign/arseeding:2.0.0` for `arseeding:local` in the Docker command above.

Supply the wallet at runtime. If `USE_S3=true`, also supply `S3_ACC_KEY` and `S3_SECRET_KEY` at runtime. The image has no default S3 credentials.

### Configuration and storage

Most settings accept environment variables and corresponding lowercase flags. For example, `USE_SQLITE=true` is equivalent to `--use_sqlite`. The separate [`cli/arseeding`](cli/arseeding/cmd/) entry point reads YAML. The binary built by `make` does not read `arseeding.yaml`.

#### Wallet configuration

Both entry points resolve the wallet settings before calling `arseeding.New()`. The main CLI uses flags and environment variables. The [YAML CLI](cli/arseeding/cmd/root.go) uses Viper and accepts the same environment variables even when the wallet fields are absent from the file.

| Environment variable | Main CLI flag | YAML field |
| --- | --- | --- |
| `KEY_JSON` | `--key_json` | `rollupKeyJSON` |
| `KEY_PATH` | `--key_path` | `rollupKeyPath` |

For each setting, an explicit flag overrides its environment variable. In the YAML CLI, a nonempty environment variable overrides the corresponding YAML field. Quote inline JSON as a YAML string. Prefer injecting `KEY_JSON` through a secret manager because command arguments can appear in process listings and shell history.

A nonblank JSON value takes precedence over the file path, even an explicit `--key_path`. Invalid JSON or an unreadable JWK stops startup without trying another wallet. If the resolved JSON is empty or whitespace, the server reads the wallet file. To override an inherited `KEY_JSON` for one run, pass `--key_json= --key_path=/path/to/wallet.json`.

#### Server settings

| Variable | Default | Purpose |
| --- | --- | --- |
| `KEY_JSON` | Unset | Raw private JWK JSON for the bundler wallet |
| `KEY_PATH` | `./data/bundler-keyfile.json` | Wallet file used when `KEY_JSON` is unset or blank |
| `AR_NODE` | `https://arweave.net` | Arweave node or gateway |
| `PAY` | `https://api-dev.everpay.io` | everPay API |
| `CU_URL` | `https://cu.ar-io.dev` | AO compute unit for ArNS resolution |
| `PORT` | `:8080` | HTTP listen address. Keep the leading colon because the internal client prepends `127.0.0.1` |
| `USE_SQLITE` | `false` | Use SQLite in place of the default MySQL connection configured by the `MYSQL` DSN |
| `SQLITE_DIR` | `./data/sqlite` | Directory for the SQLite database `seed.sqlite` |
| `DB_DIR` | `./data/bolt` | Directory for the BoltDB database `seed.db` |
| `BUNDLE_INTERVAL` | `120` | Seconds between checks for orders ready to bundle |
| `NO_FEE` | `false` | Skip the payment wait for signed items. Bundling still runs and requires a supported currency and fee rate |
| `MANIFEST` | `true` | Enable manifest routing and ArNS resolution middleware |

[At startup](arseeding.go), the server opens two stores. MySQL or SQLite holds orders, on-chain status, and configuration. BoltDB holds transactions, chunks, items, and tasks. To replace BoltDB, enable one of `USE_S3`, `USE_ALIYUN`, or `USE_MONGODB`. Persist both stores and make sure the server can write to `./tmpFile` in its working directory.

The server exposes [Prometheus metrics](common/metric.go) at `/metrics` on port `9000`. It prefixes the HTTP port number with `1` to get the debug port, so the default charts URL is `http://127.0.0.1:18080/debug/charts/`. Restrict access to both ports. Keep wallet files outside the repository and supply your own cloud credentials through the deployment environment. Avoid reusing credentials from the source or sample configuration.

### HTTP API and Go SDK

| Task | Request | Details |
| --- | --- | --- |
| Estimate fees | `GET /bundle/fee/:size/:currency` | Specify `size` in bytes and choose a currency from `GET /bundle/fees` |
| Submit a signed item | `POST /bundle/tx/:currency` | Send the ANS-104 binary with the header `Content-Type: application/octet-stream` |
| Have the server sign raw data | `POST /bundle/data/:currency` | Send the raw body with an `X-API-KEY` that has sufficient balance. Include `Content-Type` as a query parameter, e.g. `?Content-Type=text%2Fplain` |
| List orders | `GET /bundle/orders/:signer` | Look up orders by signer address. Pagination defaults to `cursorId=0&num=20`. To query by API key, send `X-API-KEY` with `GET /bundle/orders` |
| Read item metadata | `GET /bundle/tx/:itemId` | Returns metadata without the file contents |
| Retrieve content | `GET /:id` | Accepts an item ID or an Arweave transaction ID |
| List items in a bundle | `GET /bundle/itemIds/:arId` | Returns the item IDs mapped to the bundle transaction ID |
| Broadcast a native transaction | `POST /tx`, `POST /chunk` | Submit the transaction and its data chunks separately |

**How do I know when an upload is confirmed?** A successful submission returns an `itemId` for the individual item. Arseeding saves the item before bundling, so the content may be readable while payment is still pending. Find the [order](schema/api.go) by `itemId` and check both fields.

- `paymentStatus` tracks payment (`unpaid`, `paid`, or `expired`).
- `onChainStatus` tracks the bundle (`waiting`, `pending`, `success`, or `failed`). The server reports on-chain confirmation when `onChainStatus=success`.

For Go applications, see `SendData` and `SendDataAndPay` in the [SDK](sdk/sdk.go). The latter also initiates an everPay payment. Use the streaming methods for large files. The current [upload limit](schema/api.go) is 1 GiB per request.

### Testing and troubleshooting

- **Startup fails with `fetch fee failed`.** Check the Arweave endpoints used to [initialize the cache](cache.go), including `/info`, `/price/0`, `/price/1`, and `/tx_anchor`. Also check that `/info` is reachable on the configured `PAY` server.
- **The fee table is empty or you see `not support currency`.** Check `/bundle/fees` first. [Background jobs](jobs.go) update token prices every five minutes and refresh bundle fees every minute. If the table stays empty, inspect the price sync logs and stored token prices.
- **A custom domain returns site content or a 404 for API requests.** Check the `Host` header forwarded by the reverse proxy and `apiHostList` in the [manifest middleware](middleware.go). For an API-only deployment, set `MANIFEST=false`.
- **Local tests.** Run `go test ./cache` after building to test the in-memory cache. Some integration tests and [examples](example/) contact external services, submit transactions, or initiate payments. Check network, wallet, and storage settings before running them.
