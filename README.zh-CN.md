## Arseeding

Arseeding 已交由 [Permadao 社区](https://permadao.com) 开发和维护。最新代码请参阅[上游仓库](https://github.com/permadao/arseeding)。

[English](README.md) · **简体中文**

---

## EthSign/arseeding 开发指南

这个仓库提供一个用 Go 编写的 Arweave 网关和打包服务。它接收已签名的 Arweave 交易和分块，也可以把多个 ANS-104 数据项（Item）合并为一笔 Arweave 交易。应用可以按 ID 取回内容，按订单跟踪付款和上链进度，或通过 Manifest 和 ArNS 访问站点。

下文对应本仓库的 [服务入口](cmd/main.go) 和 [HTTP 路由](api.go)。Go 模块沿用 `github.com/everFinance/arseeding`，[Go SDK](sdk/) 的导入路径为 `github.com/everFinance/arseeding/sdk`。

### 本地启动

准备 Go（[go.mod](go.mod) 声明 Go 1.22.5，指定工具链 1.22.8）、Make 和 C 编译器。下面使用 SQLite 和 BoltDB，无需另装 MySQL。SQLite 驱动需要启用 CGO。启动前确认 `8080`、`18080` 和 `9000` 端口可用，端口冲突时可用下方的容器方式运行。

1. 在仓库根目录构建服务。[`make`](Makefile) 会先执行 `go mod tidy`，再编译 `./cmd`。整理依赖可能会修改 `go.mod`。

   ```sh
   CGO_ENABLED=1 make
   ```

2. 准备一个独立的 Arweave 测试钱包。下面的示例从 JWK 文件加载钱包。如果环境中已注入 `KEY_JSON`，可省略 `KEY_PATH` 这一行。启动时服务会读取钱包、迁移数据库、连接 everPay，并向 Arweave 节点获取网络信息、价格和交易锚点。

   ```sh
   KEY_PATH="$HOME/.config/arseeding/bundler-keyfile.json" \
   USE_SQLITE=true \
   PORT=:8080 \
   ./build/arseeding
   ```

3. 在另一个终端执行只读检查。根路径应返回包含 `"Name":"Arseeding"` 的 JSON，第二个请求返回打包钱包的公开地址。按 `Ctrl+C` 停止服务。

   ```sh
   base=http://127.0.0.1:8080
   curl -fsS "$base/"
   curl -fsS "$base/bundle/bundler"
   curl -fsS "$base/bundle/fees"
   ```

> 默认 `AR_NODE` 指向 Arweave 公共网关，`PAY` 指向 everPay 开发环境。启动后后台任务会自动处理符合条件的订单，实际打包可能消耗钱包中的 AR。请在隔离环境中使用测试数据，避免上传明文合同、私钥等敏感内容。

#### 在 Docker 中使用 KEY_JSON

通过密钥管理服务将完整的私有 JWK 原始 JSON 注入环境变量 `KEY_JSON`。服务直接从内存加载，无需创建钱包文件。下面用 `-e KEY_JSON` 将已导出的变量传入容器，命令行中无需填写私钥。能查看容器环境变量的人也能读取该密钥，请勿将其写入日志、代码仓库或镜像。

修改 `PORT` 会同时改变 API 和调试端口，指标端口仍固定为 `9000`。如果宿主机已有服务占用这些端口，可以在容器内保留默认值，只将 API 映射到本机空闲端口。[Dockerfile](Dockerfile) 使用独立的构建阶段编译 Go 程序，[构建上下文](.dockerignore) 排除了本地数据、测试和示例配置。

```sh
docker build -t arseeding:local .
docker run --rm -p 127.0.0.1:8573:8080 \
  -e USE_SQLITE=true -e KEY_JSON \
  -v arseeding-data:/app/data \
  arseeding:local
```

将只读检查中的 `base` 改为 `http://127.0.0.1:8573`，提交数据前请核对 `/bundle/bundler` 返回的钱包地址。容器退出后数据库保留在 `arseeding-data` 卷中。

若继续挂载钱包文件，将 `-e KEY_JSON` 替换为 `-e KEY_PATH=/bundler.json`，并添加 `--mount "type=bind,src=$HOME/.config/arseeding/bundler-keyfile.json,dst=/bundler.json,readonly"`。宿主机上的源文件须预先存在。

#### 手动发布版本到 GHCR

本仓库的发布版本从 **`2.0.0`** 开始，遵循[语义化版本规范（SemVer）](https://semver.org/lang/zh-CN/spec/v2.0.0.html)。版本号采用 `主版本号.次版本号.修订号` 格式。API 出现不兼容变更时递增主版本号，新增向后兼容的功能时递增次版本号，修复问题且保持向后兼容时递增修订号。

[发布工作流](.github/workflows/ghcr.yml) 仅支持手动触发。工作流进入默认分支后，打开 **Actions → Publish image to GHCR → Run workflow**，选择要构建的分支，输入不带 `v` 前缀的版本号，例如 `2.0.0`。预发布版本可填写 `2.0.0-rc.1`。

输入 `2.0.0` 后，运行名称为 **Release 2.0.0**，工作流依次执行以下步骤。

1. 校验版本号。如果 Git 标签 `v2.0.0` 已存在，在构建前停止。
2. 基于选定的提交构建 `linux/amd64` 镜像，仅推送 `ghcr.io/ethsign/arseeding:2.0.0`，不更新 `latest` 和分支标签。
3. 为同一提交创建 Git 标签 `v2.0.0`，发布 GitHub Release，附上镜像摘要和[自动生成的更新日志](https://docs.github.com/en/repositories/releasing-projects-on-github/automatically-generated-release-notes)。更新日志保存在 Release 页面，不会额外提交代码。

工作流使用 `GITHUB_TOKEN`。构建任务需要 `packages: write` 和 `contents: read` 权限，发布任务需要 `contents: write` 权限。如果仅发布任务失败，可单独重跑失败任务，复用已推送的镜像。仓库独立的 [Drone 流水线](.drone.yml) 若已启用，也会监听 Git 标签事件。

要运行已发布的版本，跳过本地构建，将上方 Docker 命令中的 `arseeding:local` 替换为 `ghcr.io/ethsign/arseeding:2.0.0`。

请在运行时提供钱包。镜像中没有默认 S3 凭据，启用 `USE_S3=true` 时还需在运行时提供 `S3_ACC_KEY` 和 `S3_SECRET_KEY`。

### 配置与存储

大多数配置项支持环境变量或同名小写参数，例如 `USE_SQLITE=true` 对应 `--use_sqlite`。[`cli/arseeding`](cli/arseeding/cmd/) 是另一个使用 YAML 的入口，`make` 生成的程序不读取 `arseeding.yaml`。

#### 钱包配置

两个入口都先解析钱包配置，再将结果传给 `arseeding.New()`。主程序使用命令行参数和环境变量。[YAML 入口](cli/arseeding/cmd/root.go) 使用 Viper，即使配置文件中没有钱包字段，也可以读取相同的环境变量。

| 环境变量 | 主程序参数 | YAML 字段 |
| --- | --- | --- |
| `KEY_JSON` | `--key_json` | `rollupKeyJSON` |
| `KEY_PATH` | `--key_path` | `rollupKeyPath` |

对于同一配置项，主程序优先使用显式传入的命令行参数，YAML 入口优先使用非空环境变量。在 YAML 中直接填写 JSON 时，请将其作为字符串加引号。命令行参数可能出现在进程列表和 Shell 历史记录中，建议通过密钥管理服务注入 `KEY_JSON`。

解析后的 JSON 有内容时，优先使用该钱包，即使显式传入了 `--key_path`。如果 JSON 格式错误或无法解析为私有 JWK，服务会停止启动，避免切换到其他钱包。JSON 未设置、为空字符串或纯空白时，沿用文件加载方式。若本次启动要忽略环境中已有的 `KEY_JSON`，可传入 `--key_json= --key_path=/path/to/wallet.json`。

#### 服务配置

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `KEY_JSON` | 未设置 | 打包钱包的私有 JWK 原始 JSON |
| `KEY_PATH` | `./data/bundler-keyfile.json` | `KEY_JSON` 未设置或为空白时使用的钱包文件路径 |
| `AR_NODE` | `https://arweave.net` | Arweave 节点或网关 |
| `PAY` | `https://api-dev.everpay.io` | everPay API |
| `CU_URL` | `https://cu.ar-io.dev` | ArNS 解析使用的 AO 计算单元 |
| `PORT` | `:8080` | HTTP 监听地址，保留前导冒号，内部客户端会拼接 `127.0.0.1` |
| `USE_SQLITE` | `false` | 默认用 `MYSQL` 指定的 DSN 连接 MySQL，开启后改用 SQLite |
| `SQLITE_DIR` | `./data/sqlite` | SQLite 目录，数据库文件为 `seed.sqlite` |
| `DB_DIR` | `./data/bolt` | BoltDB 目录，数据库文件为 `seed.db` |
| `BUNDLE_INTERVAL` | `120` | 后台检查待打包订单的间隔，单位为秒 |
| `NO_FEE` | `false` | 开启后签名 Item 可跳过等待付款，仍需有效币种和费率，仍会执行打包 |
| `MANIFEST` | `true` | 启用 Manifest 路由和 ArNS 域名解析中间件 |

[服务初始化](arseeding.go) 会同时打开两类存储。MySQL 或 SQLite 保存订单、上链状态和配置。BoltDB 保存交易、分块、Item 和任务，可通过 `USE_S3`、`USE_ALIYUN` 或 `USE_MONGODB` 选择一种替代存储。部署时需持久化两类数据，并确保工作目录下的 `./tmpFile` 可写。

主程序在 `9000` 端口提供 [Prometheus 指标](common/metric.go)（`/metrics`），在 HTTP 端口号前加 `1` 得到调试端口（默认 `http://127.0.0.1:18080/debug/charts/`）。请限制这些端口的访问范围。钱包放在仓库外，云服务凭据由部署环境注入，避免直接沿用源码或示例配置中的凭据。

### 接入与查询

| 需求 | 请求 | 说明 |
| --- | --- | --- |
| 估算费用 | `GET /bundle/fee/:size/:currency` | `size` 以字节计，币种取自 `GET /bundle/fees` |
| 提交已签名 Item | `POST /bundle/tx/:currency` | 请求体为 ANS-104 二进制，HTTP 头须为 `Content-Type: application/octet-stream` |
| 由服务签名 | `POST /bundle/data/:currency` | 请求体为原始数据，需 `X-API-KEY` 和相应余额。查询参数必须包含 `Content-Type`，例如 `?Content-Type=text%2Fplain` |
| 查询订单 | `GET /bundle/orders/:signer` | 按签名地址查询，默认 `cursorId=0&num=20`。使用 API Key 时可带 `X-API-KEY` 请求 `GET /bundle/orders` |
| 查看 Item 元数据 | `GET /bundle/tx/:itemId` | 返回元数据，不含文件正文 |
| 取回内容 | `GET /:id` | 接受 Item ID 或 Arweave 交易 ID |
| 查询打包关系 | `GET /bundle/itemIds/:arId` | 按打包交易 ID 查询已建立映射的 Item ID 列表 |
| 广播原生交易 | `POST /tx`、`POST /chunk` | 分别提交交易和数据分块 |

**如何判断上传完成？** 提交成功返回的 `itemId` 标识单个数据项。服务在打包前就会保存 Item，因此能读取内容时，订单可能仍在等待付款。按 `itemId` 匹配[订单](schema/api.go)，分别检查 `paymentStatus`（`unpaid`、`paid`、`expired`）和 `onChainStatus`（`waiting`、`pending`、`success`、`failed`）。以 `onChainStatus=success` 判断服务已确认上链。

使用 Go 接入时，可参考 [SDK](sdk/sdk.go) 的 `SendData` 和 `SendDataAndPay`。后者还会发起 everPay 支付。大文件可使用对应的流式方法。当前[上传限制](schema/api.go)为单次最多 1 GiB。

### 开发与排查

- **启动报 `fetch fee failed`** 时，检查 [Arweave 缓存初始化](cache.go) 所需的 `/info`、`/price/0`、`/price/1` 和 `/tx_anchor`，并确认 `PAY` 的 `/info` 可访问。
- **费率为空或提示 `not support currency`** 时，先查 `/bundle/fees`。[后台任务](jobs.go) 每 5 分钟更新代币价格，每分钟刷新打包费率。若持续为空，检查价格同步日志和数据库中的代币价格。
- **自定义域名访问 API 时返回站点内容或 404**，请检查反向代理传递的 `Host` 和 [Manifest 中间件](middleware.go) 的 `apiHostList`。仅提供 API 时可设置 `MANIFEST=false`。
- **本地测试**可在构建后运行 `go test ./cache` 检查内存缓存。部分集成测试和 [示例](example/) 会连接外部服务、提交交易或发起支付，运行前先核对网络、钱包和存储配置。
