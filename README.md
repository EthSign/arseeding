## Arseeding
Arseeding has been handed over to the [Permadao community](https://permadao.com) for development and maintenance.    
To obtain the latest code, please visit [repo](https://github.com/permadao/arseeding).

**English** · [简体中文](README.zh-CN.md)

---

## EthSign/arseeding developer guide

EthSign maintains this self-hosted Arweave gateway and bundler. Your wallet signs ANS-104 items, submits bundles and pays Arweave network fees. The service tracks confirmations without a payment provider, prepaid balances or token price feeds.

This guide covers the [server](cmd/main.go) and [HTTP routes](api.go) in this repository. The Go module retains the path `github.com/everFinance/arseeding`. Import the [Go SDK](sdk/) as `github.com/everFinance/arseeding/sdk`.

### Run locally

Install Go, Make, and a C compiler. [go.mod](go.mod) declares Go 1.22.5 and specifies the Go 1.22.8 toolchain. This setup uses SQLite and BoltDB, so you can run it without MySQL. The SQLite driver requires CGO.

Check that ports `8080`, `18080`, and `9000` are available. If any are in use, follow the Docker instructions below.

1. Build the server from the repository root. [`make`](Makefile) runs `go mod tidy` before compiling `./cmd`, which may update `go.mod`.

   ```sh
   CGO_ENABLED=1 make
   ```

2. Use a dedicated Arweave test wallet. Omit `KEY_PATH` if you already supply `KEY_JSON`. To test uploads, export a separate `NO_FEE_API_KEY` from your secret manager. Startup loads the wallet, migrates the database and fetches network information, transaction prices and an anchor from Arweave.

   ```sh
   KEY_PATH="$HOME/.config/arseeding/bundler-keyfile.json" \
   USE_SQLITE=true \
   PORT=:8080 \
   ./build/arseeding
   ```

3. Run these read-only checks in another terminal. Verify the service name and the public bundler address. Press `Ctrl+C` to stop the server.

   ```sh
   base=http://127.0.0.1:8080
   curl -fsS "$base/"
   curl -fsS "$base/bundle/bundler"
   ```

> The default `AR_NODE` is a public gateway. Set it to your own node for a private deployment. Background jobs automatically bundle eligible orders and spend AR. Use isolated test data and keep private keys and confidential documents out of uploads.

#### Run with Docker and KEY_JSON

Have your secret manager set `KEY_JSON` to the full private JWK as raw JSON. The server reads it in memory without creating a wallet file. The `-e KEY_JSON` option passes the exported value to the container without putting the key in the command line. Anyone with access to the container environment can read it. Keep the value out of logs, source control, and images.

Changing `PORT` also changes the debug port. The metrics port stays fixed at `9000`. To avoid conflicts, keep the defaults inside the container and publish only the API on an available local port. The [Dockerfile](Dockerfile) builds the Go binary in a separate stage. [The build context](.dockerignore) excludes local data, tests, and example configurations.

```sh
docker build -t arseeding:local .
docker run --rm -p 127.0.0.1:8573:8080 \
  -e USE_SQLITE=true -e KEY_JSON -e NO_FEE_API_KEY \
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

The workflow embeds the Git tag in the binary. For release `2.0.0`, the `Version` field of `GET /` and both CLI entry points with `--version` report `v2.0.0`. The bundle's `App-Version` tag uses `2.0.0`. Local builds report `dev` by default. To test a specific version, run `docker build --build-arg VERSION=v2.0.0-rc.1 -t arseeding:local .` and `docker run --rm arseeding:local --version`.

Supply the wallet at runtime. For S3, choose [an ECS task role or static credentials](#s3-credentials-and-ecs-task-roles).

### Configuration and storage

Most settings accept environment variables and corresponding lowercase flags. For example, `USE_SQLITE=true` is equivalent to `--use_sqlite`. The separate [`cli/arseeding`](cli/arseeding/cmd/) entry point reads YAML. The binary built by `make` does not read `arseeding.yaml`.

#### Wallet configuration

Both entry points resolve the wallet settings before calling `arseeding.New()`. The main CLI uses flags and environment variables. The [YAML CLI](cli/arseeding/cmd/root.go) uses Viper and accepts the same environment variables even when the wallet fields are absent from the file.

| Environment variable | Main CLI flag | YAML field |
| --- | --- | --- |
| `KEY_JSON` | `--key_json` | `rollupKeyJSON` |
| `KEY_PATH` | `--key_path` | `rollupKeyPath` |
| `NO_FEE_API_KEY` | `--no_fee_api_key` | `noFeeApiKey` |

For each setting, an explicit flag overrides its environment variable. In the YAML CLI, a nonempty environment variable overrides the corresponding YAML field. Quote inline JSON as a YAML string. Prefer injecting `KEY_JSON` through a secret manager because command arguments can appear in process listings and shell history.

A nonblank JSON value takes precedence over the file path, even an explicit `--key_path`. Invalid JSON or an unreadable JWK stops startup without trying another wallet. If the resolved JSON is empty or whitespace, the server reads the wallet file. To override an inherited `KEY_JSON` for one run, pass `--key_json= --key_path=/path/to/wallet.json`.

#### Server settings

| Variable | Default | Purpose |
| --- | --- | --- |
| `KEY_JSON` | Unset | Raw private JWK JSON for the bundler wallet |
| `KEY_PATH` | `./data/bundler-keyfile.json` | Wallet file used when `KEY_JSON` is unset or blank |
| `AR_NODE` | `https://arweave.net` | Arweave node or gateway |
| `NO_FEE_API_KEY` | Unset | Static upload secret. Without it, only existing v1.0.19 allowlist keys are accepted |
| `CU_URL` | Unset | Optional AO compute unit for ArNS when manifests are enabled |
| `PORT` | `:8080` | HTTP listen address. Keep the leading colon because the internal client prepends `127.0.0.1` |
| `USE_SQLITE` | `false` | Use SQLite in place of the default MySQL connection configured by the `MYSQL` DSN |
| `SQLITE_DIR` | `./data/sqlite` | Directory for the SQLite database `seed.sqlite` |
| `DB_DIR` | `./data/bolt` | Directory for the BoltDB database `seed.db` |
| `USE_S3` | `false` | Store objects and tasks in S3 |
| `S3_REGION` | `ap-northeast-1` | Region of the S3 buckets |
| `S3_PREFIX` | `arseed` | Bucket name prefix. Keep the original value when migrating |
| `S3_ACC_KEY`, `S3_SECRET_KEY` | Unset | Optional static credential pair. Omit both to use the AWS SDK credential chain |
| `BUNDLE_INTERVAL` | `120` | Seconds between checks for orders ready to bundle |
| `DISCOVER_PEERS` | `false` | Load cached peers and discover additional Arweave peers for sync and broadcast |
| `MANIFEST` | `false` | Enable manifest routing |

[At startup](arseeding.go), the server opens two stores. MySQL or SQLite holds orders, on-chain status, and configuration. BoltDB holds transactions, chunks, items, and tasks. To replace BoltDB, enable one of `USE_S3`, `USE_ALIYUN`, or `USE_MONGODB`. Persist both stores and make sure the server can write to `./tmpFile` in its working directory.

The server exposes [Prometheus metrics](common/metric.go) at `/metrics` on port `9000`. It prefixes the HTTP port number with `1` to get the debug port, so the default charts URL is `http://127.0.0.1:18080/debug/charts/`. Restrict access to both ports. Keep wallet files outside the repository and supply your own cloud credentials through the deployment environment. Avoid reusing credentials from the source or sample configuration.

#### S3 credentials and ECS task roles

With `USE_S3=true`, the server selects credentials from the resolved configuration. The main CLI accepts `S3_ACC_KEY` and `S3_SECRET_KEY` or the corresponding flags. The YAML CLI uses `s3KV.accKey` and `s3KV.secretKey`.

- **Both set** — The static pair takes priority, including on ECS. If S3 rejects it, the server does not retry with another identity.
- **Both unset or empty** — The [AWS SDK credential chain](https://docs.aws.amazon.com/sdk-for-go/v1/developer-guide/configuring-sdk.html) can obtain and refresh temporary ECS task credentials. Standard AWS environment credentials and shared profiles can take precedence over the task role.
- **Incomplete pair or whitespace-only value** — Startup fails before any S3 request.

For **ECS or Fargate**, use an image built with this change. The published `2.0.0-rc.2` image still requires static keys.

1. Set [`taskRoleArn`](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/task-iam-roles.html) on the task definition to the role with S3 access. The task execution role (`executionRoleArn`) handles image pulls and secret injection.
2. Set `USE_S3=true` and keep the original `S3_REGION` and `S3_PREFIX`. Remove both static keys from the container's environment and secrets. Leave out `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` and mounted credential profiles so the SDK can use the task role.
3. Inject `KEY_JSON` and `MYSQL` separately through ECS secrets. The task role only changes S3 authentication. Stop the old bundler before starting a task on the same queue.

With `USE_S3=true`, [S3 initialization](rawdb/s3.go) calls [HeadBucket](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadBucket.html) for each bucket under `S3_PREFIX`. Grant `s3:ListBucket` on those buckets. The server reuses accessible buckets and calls `CreateBucket` only on a not-found response. If all buckets already exist, startup needs no `s3:CreateBucket` permission. Access denied, region mismatches, and network errors stop initialization.

Grant the [object permissions](https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-with-s3-policy-actions.html) `s3:GetObject`, `s3:PutObject`, `s3:DeleteObject` and `s3:AbortMultipartUpload` on objects in the service's buckets. Only use a trusted `S3_ENDPOINT` because signed requests can include a session token.

### Upgrade from v1.0.19

1. Rehearse on a database copy with isolated storage, a test wallet and a test node. Check the current bundler address, a few historical item IDs and the number of orders in each state. Keep the previous image for rollback. Never run two bundlers against the same live queue.
2. Stop incoming writes and the old container. Back up MySQL and preserve the wallet, S3 objects and pending tasks. Reuse the same `MYSQL`, wallet, `S3_REGION` and `S3_PREFIX`. The server reuses all ten v1.0.19 buckets and their original object keys. No extra bucket or data copy is required.
3. Replace the image in your existing command. The Docker entry point accepts both `docker run … IMAGE arseeding` and `docker run … IMAGE`. The example keeps the v1.0.19 command, static S3 credentials and existing `api_keys` table. For role-based access, omit `-e S3_ACC_KEY -e S3_SECRET_KEY`. Export the remaining settings securely and adjust the bind address for your reverse proxy.

   ```sh
   docker run -d --name arseeding -p 127.0.0.1:8080:8080 \
     -e GIN_MODE=release -e MYSQL -e USE_S3=true \
     -e S3_ACC_KEY -e S3_SECRET_KEY -e S3_REGION -e S3_PREFIX \
     -e KEY_PATH=/arseeding/data/keyfile.json \
     --mount type=bind,src=/home/ec2-user/keyfile.json,dst=/arseeding/data/keyfile.json,readonly \
     arseeding:local arseeding
   ```

4. Verify the wallet address, read old items and check the queue before reopening writes. Old `paid` / `waiting` orders with a null `sort` enter the regular queue. Completed orders and historical unpaid orders stay out. Before rollback, stop the new writer and reconcile any orders and Arweave submissions made since the backup.

**MySQL 8 migration.** With manifests disabled, upgrading the v1.0.19 schema adds only the nullable `orders.sort` column and the `params` table. The server preserves `orders.on_chain_status` as `LONGTEXT` and keeps the existing index on `ip_rate_whitelists.available`. It neither creates nor drops `idx5` on orders or `idx3` on the whitelist.

The server preserves existing billing tables, order statistics and Kafka columns. It no longer provides the statistics endpoints or publishes Kafka events. Remove `--use_kafka` and `--kafka_uri` from any startup commands that use them.

**Key selection.** A nonblank `NO_FEE_API_KEY` is the only accepted upload key. To keep one existing client unchanged, set it to the value the client sends as `ARWEAVE_NO_FEE_API_KEY`. To retain multiple legacy keys, leave it unset or blank. The server then checks the existing `api_keys` table with an exact, case-sensitive match. With neither source, protected requests fail. New orders record a key fingerprint. Key-based queries include legacy rows stored under the same key. Removing the static setting can re-enable old allowlist entries. After a rollback, v1.0.19 cannot find fingerprinted orders by API key.

**Breaking changes.** The server ignores the old `NO_FEE` and `PAY` environment variables. Remove `--pay` from scripts. Currency-suffixed uploads, fee estimates, prepaid keys, deposits, refunds and SDK payment methods have been removed. A key from `auto_api_keys` alone grants no access. Existing order fields remain readable. The default bundle tags contain only app and bundle metadata. Use `TAGS` for your own extra tags.

### HTTP API and Go SDK

Run this example against a test instance. The body contains raw JSON. The required `Content-Type` **query parameter** and any other query parameters become signed tags. Never send the key in the URL. Use HTTPS outside localhost.

```sh
curl -fsS "$base/bundle/data?Content-Type=application/json" \
  -H "X-API-KEY: ${NO_FEE_API_KEY:?set the client upload key}" \
  --data-binary '{"hello":"world"}'
```

Success returns HTTP 200 with `{"itemId":"…","size":1234}`. As in v1.0.19, `size` counts the signed binary including its header. An item can be readable before confirmation. Check `onChainStatus` for `waiting`, `pending`, `success` or `failed`. The legacy `paymentStatus=paid` marks a new upload as eligible for bundling. No customer payment occurs.

| Request | Behavior |
| --- | --- |
| `POST /bundle/data` | Server signs raw bytes. Requires `X-API-KEY`. The request limit is 1 GiB. |
| `POST /bundle/tx` | Upload signed ANS-104 bytes with `Content-Type: application/octet-stream` and `X-API-KEY`. |
| `POST /bundle/tx/signData` | Requires the same key. Computes signing data without enqueuing an order. |
| `GET /bundle/orders` | List orders for `X-API-KEY`. Defaults to `cursorId=0&size=1000&sort=DESC`. Use `sort=ASC` for oldest first. |
| `GET /bundle/orders/:signer` | List orders for a signer by descending ID, including failed orders. Defaults to `cursorId=0&num=200`. |
| `GET /bundle/tx/:itemId`, `GET /:id` | Read metadata or retrieve content. |
| `GET /bundle/itemIds/:arId` | List item IDs for a bundle. |
| `POST /tx`, `POST /chunk` | Submit a native Arweave transaction and its chunks. |

Both order endpoints return the v1.0.19 JSON fields, including `createdAt`, `updatedAt`, `signer` and `signType`. They omit API keys, fingerprints and the internal queue flag. Pass the last returned `id` as `cursorId` for the next page.

The key protects bundle submission and key-based order queries. Reads, native gateway and task routes remain accessible. Restrict network access to trusted callers. `AR_NODE` also serves proxy requests and manifest lookups. Enable peer discovery only when the service should contact other nodes.

With the [Go client](sdk/client.go), call `sdk.New(baseURL).SubmitNativeData(key, body, "application/json", nil)`. Use `SubmitNativeDataStream` for a reader. For local signing, use `sdk.NewSDK(baseURL, signer)` and `SendData(data, key, options, false)`. Remove payment URLs and currency arguments from older SDK calls.

### Testing and troubleshooting

- **HTTP 400 with `Wrong X-API-KEY`** — verify the active key source and that the proxy forwards the header. A missing query tag also returns 400.
- **Startup fails with `fetch fee failed`** — check the Arweave node's `/info`, `/price/0`, `/price/1` and `/tx_anchor` endpoints. These prices are network costs.
- **Local regression checks** — run `go test -run 'TestSelfHosted|TestLegacy|TestNativeUpload|TestSignedUpload|TestCreateS3Bucket|TestS3Credentials|TestS3PendingPages|TestUploadKey|TestWallet' ./...`. Other integration tests can contact live services and submit transactions.
