## Arseeding

Arseeding 已交由 [Permadao 社区](https://permadao.com) 开发和维护。最新代码请参阅[上游仓库](https://github.com/permadao/arseeding)。

[English](README.md) · **简体中文**

---

## EthSign/arseeding 开发指南

EthSign 维护的自托管 Arweave 网关与打包服务。服务端可使用你自己的钱包签名、打包 ANS-104 数据、提交交易并跟踪上链状态。部署方承担 Arweave 网络费用。服务不依赖第三方支付、充值或代币报价。

下文对应本仓库的 [服务入口](cmd/main.go) 和 [HTTP 路由](api.go)。Go 模块沿用 `github.com/everFinance/arseeding`，[Go SDK](sdk/) 的导入路径为 `github.com/everFinance/arseeding/sdk`。

### 本地启动

准备 Go（[go.mod](go.mod) 声明 Go 1.22.5，指定工具链 1.22.8）、Make 和 C 编译器。下面使用 SQLite 和 BoltDB，无需另装 MySQL。SQLite 驱动需要启用 CGO。启动前确认 `8080`、`18080` 和 `9000` 端口可用，端口冲突时可用下方的容器方式运行。

1. 在仓库根目录构建服务。[`make`](Makefile) 会先执行 `go mod tidy`，再编译 `./cmd`。整理依赖可能会修改 `go.mod`。

   ```sh
   CGO_ENABLED=1 make
   ```

2. 准备一个独立的 Arweave 测试钱包。已注入 `KEY_JSON` 时可省略 `KEY_PATH`。要测试上传，请先通过密钥管理服务导出独立的 `NO_FEE_API_KEY`。启动时服务会读取钱包、迁移数据库并从 Arweave 节点获取网络信息、网络费用及交易锚点。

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
   ```

> 默认 `AR_NODE` 指向公共网关。自建网络请显式指定自己的节点。启动后会自动打包符合条件的订单并消耗钱包中的 AR。请在隔离环境测试，避免上传明文合同、密钥等敏感信息。

#### 在 Docker 中使用 KEY_JSON

通过密钥管理服务将完整的私有 JWK 原始 JSON 注入环境变量 `KEY_JSON`。服务直接从内存加载，无需创建钱包文件。下面用 `-e KEY_JSON` 将已导出的变量传入容器，命令行中无需填写私钥。能查看容器环境变量的人也能读取该密钥，请勿将其写入日志、代码仓库或镜像。

修改 `PORT` 会同时改变 API 和调试端口，指标端口仍固定为 `9000`。如果宿主机已有服务占用这些端口，可以在容器内保留默认值，只将 API 映射到本机空闲端口。[Dockerfile](Dockerfile) 使用独立的构建阶段编译 Go 程序，[构建上下文](.dockerignore) 排除了本地数据、测试和示例配置。

```sh
docker build -t arseeding:local .
docker run --rm -p 127.0.0.1:8573:8080 \
  -e USE_SQLITE=true -e KEY_JSON -e NO_FEE_API_KEY \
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

工作流会将 Git 标签写入二进制文件。发布 `2.0.0` 时，`GET /` 的 `Version` 字段和两个 CLI 入口的 `--version` 都会显示 `v2.0.0`，打包交易的 `App-Version` 标签为 `2.0.0`。本地构建默认显示 `dev`。如需验证指定版本，可先运行 `docker build --build-arg VERSION=v2.0.0-rc.1 -t arseeding:local .`，再运行 `docker run --rm arseeding:local --version`。

请在运行时提供钱包。S3 认证可选择 [ECS 任务角色或静态密钥](#s3-凭据与-ecs-任务角色)。

### 配置与存储

大多数配置项支持环境变量或同名小写参数，例如 `USE_SQLITE=true` 对应 `--use_sqlite`。[`cli/arseeding`](cli/arseeding/cmd/) 是另一个使用 YAML 的入口，`make` 生成的程序不读取 `arseeding.yaml`。

#### 钱包配置

两个入口都先解析钱包配置，再将结果传给 `arseeding.New()`。主程序使用命令行参数和环境变量。[YAML 入口](cli/arseeding/cmd/root.go) 使用 Viper，即使配置文件中没有钱包字段，也可以读取相同的环境变量。

| 环境变量 | 主程序参数 | YAML 字段 |
| --- | --- | --- |
| `KEY_JSON` | `--key_json` | `rollupKeyJSON` |
| `KEY_PATH` | `--key_path` | `rollupKeyPath` |
| `NO_FEE_API_KEY` | `--no_fee_api_key` | `noFeeApiKey` |

对于同一配置项，主程序优先使用显式传入的命令行参数，YAML 入口优先使用非空环境变量。在 YAML 中直接填写 JSON 时，请将其作为字符串加引号。命令行参数可能出现在进程列表和 Shell 历史记录中，建议通过密钥管理服务注入 `KEY_JSON`。

解析后的 JSON 有内容时，优先使用该钱包，即使显式传入了 `--key_path`。如果 JSON 格式错误或无法解析为私有 JWK，服务会停止启动，避免切换到其他钱包。JSON 未设置、为空字符串或纯空白时，沿用文件加载方式。若本次启动要忽略环境中已有的 `KEY_JSON`，可传入 `--key_json= --key_path=/path/to/wallet.json`。

#### 服务配置

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `KEY_JSON` | 未设置 | 打包钱包的私有 JWK 原始 JSON |
| `KEY_PATH` | `./data/bundler-keyfile.json` | `KEY_JSON` 未设置或为空白时使用的钱包文件路径 |
| `AR_NODE` | `https://arweave.net` | Arweave 节点或网关 |
| `NO_FEE_API_KEY` | 未设置 | 静态上传密钥。未设置时仅接受 v1.0.19 原白名单中的密钥 |
| `CU_URL` | 未设置 | 启用 Manifest 后，可指定 AO 计算单元以开启 ArNS 解析 |
| `PORT` | `:8080` | HTTP 监听地址，保留前导冒号，内部客户端会拼接 `127.0.0.1` |
| `USE_SQLITE` | `false` | 默认用 `MYSQL` 指定的 DSN 连接 MySQL，开启后改用 SQLite |
| `SQLITE_DIR` | `./data/sqlite` | SQLite 目录，数据库文件为 `seed.sqlite` |
| `DB_DIR` | `./data/bolt` | BoltDB 目录，数据库文件为 `seed.db` |
| `USE_S3` | `false` | 使用 S3 保存对象和任务 |
| `S3_REGION` | `ap-northeast-1` | S3 桶所在区域 |
| `S3_PREFIX` | `arseed` | 桶名前缀，迁移时沿用原值 |
| `S3_ACC_KEY`、`S3_SECRET_KEY` | 未设置 | 可选的静态密钥对。两项都不设置时使用 AWS SDK 默认凭据链 |
| `BUNDLE_INTERVAL` | `120` | 后台检查待打包订单的间隔，单位为秒 |
| `DISCOVER_PEERS` | `false` | 加载缓存节点并发现更多 Arweave 节点，用于同步与广播 |
| `MANIFEST` | `false` | 开启 Manifest 路由 |

[服务初始化](arseeding.go) 会同时打开两类存储。MySQL 或 SQLite 保存订单、上链状态和配置。BoltDB 保存交易、分块、Item 和任务，可通过 `USE_S3`、`USE_ALIYUN` 或 `USE_MONGODB` 选择一种替代存储。部署时需持久化两类数据，并确保工作目录下的 `./tmpFile` 可写。

主程序在 `9000` 端口提供 [Prometheus 指标](common/metric.go)（`/metrics`），在 HTTP 端口号前加 `1` 得到调试端口（默认 `http://127.0.0.1:18080/debug/charts/`）。请限制这些端口的访问范围。钱包放在仓库外，云服务凭据由部署环境注入，避免直接沿用源码或示例配置中的凭据。

#### S3 凭据与 ECS 任务角色

启用 `USE_S3=true` 后，服务按解析后的配置选择凭据。主程序读取 `S3_ACC_KEY` 和 `S3_SECRET_KEY` 或对应的命令行参数，YAML 入口使用 `s3KV.accKey` 和 `s3KV.secretKey`。

- **两项均已设置** — 优先使用静态密钥，即使运行在 ECS 上也一样。S3 拒绝访问时不会切换身份重试。
- **两项均未设置或为空字符串** — 使用 [AWS SDK 默认凭据链](https://docs.aws.amazon.com/sdk-for-go/v1/developer-guide/configuring-sdk.html)，由 SDK 获取并刷新 ECS 任务角色的临时凭据。标准 AWS 环境变量中的凭据和共享配置文件中的凭据可能优先于任务角色。
- **只设置一项或某项仅含空白字符** — 服务在发起 S3 请求前停止启动并报错。

部署到 **ECS 或 Fargate** 时，请使用包含此改动的镜像。已发布的 `2.0.0-rc.2` 仍需静态密钥。

1. 在任务定义中将 [`taskRoleArn`](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/task-iam-roles.html) 指向具有 S3 权限的任务角色。任务执行角色 `executionRoleArn` 负责拉取镜像、注入密钥等操作。
2. 设置 `USE_S3=true`，沿用原来的 `S3_REGION` 和 `S3_PREFIX`。从容器环境变量和 Secrets 中移除两项静态密钥。不要额外注入 `AWS_ACCESS_KEY_ID`、`AWS_SECRET_ACCESS_KEY`、`AWS_SESSION_TOKEN` 或挂载 AWS 凭据文件，以便 SDK 使用任务角色。
3. 通过 ECS Secrets 单独注入 `KEY_JSON` 和 `MYSQL`。任务角色只改变 S3 认证方式。新任务接管同一队列前，先停止旧打包实例。

启用 `USE_S3=true` 时，[S3 初始化逻辑](rawdb/s3.go) 会对 `S3_PREFIX` 对应的每个桶调用 [HeadBucket](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadBucket.html)，需要这些桶的 `s3:ListBucket` 权限。服务直接复用已有且可访问的桶，仅在返回“未找到”时调用 `CreateBucket`。如果所有桶均已存在，启动时无需 `s3:CreateBucket` 权限。遇到访问被拒绝、区域不匹配或网络错误时，服务会停止初始化。

请为服务所用桶内的对象授予 [S3 对象操作权限](https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-with-s3-policy-actions.html)，包括 `s3:GetObject`、`s3:PutObject`、`s3:DeleteObject` 和 `s3:AbortMultipartUpload`。签名请求可能携带会话令牌，`S3_ENDPOINT` 只应指向可信服务。

### 从 v1.0.19 升级

1. 先使用数据库副本、隔离的对象存储、测试钱包和测试节点演练。记录原打包钱包地址、几个历史 Item ID 和各状态订单数量，保留旧镜像用于回滚。避免两个实例同时处理同一批线上订单。
2. 暂停写入并停止旧容器，备份 MySQL，保留钱包、S3 对象和待处理任务。沿用原来的 `MYSQL`、钱包、`S3_REGION` 和 `S3_PREFIX`。服务复用 v1.0.19 的十个桶和原有对象 Key，无需额外建桶或搬迁数据。
3. 替换原启动命令中的镜像名。镜像名后的 `arseeding` 可以保留，也可以省略。下例沿用 v1.0.19 的启动方式、静态 S3 密钥和原有 `api_keys` 白名单。使用角色认证时，去掉 `-e S3_ACC_KEY -e S3_SECRET_KEY`。请通过安全渠道注入其余配置，并按反向代理部署方式调整端口绑定地址。

   ```sh
   docker run -d --name arseeding -p 127.0.0.1:8080:8080 \
     -e GIN_MODE=release -e MYSQL -e USE_S3=true \
     -e S3_ACC_KEY -e S3_SECRET_KEY -e S3_REGION -e S3_PREFIX \
     -e KEY_PATH=/arseeding/data/keyfile.json \
     --mount type=bind,src=/home/ec2-user/keyfile.json,dst=/arseeding/data/keyfile.json,readonly \
     arseeding:local arseeding
   ```

4. 恢复写入前核对钱包地址、历史文件和打包队列。历史订单中状态为 `paid` 和 `waiting` 且 `sort` 为空的记录会进入普通打包队列。已完成和历史未付款订单不会重新打包。回滚前先停止新实例，核对备份后新增的订单及已提交的链上交易。

**MySQL 8 迁移**　关闭 Manifest 时，从 v1.0.19 升级只新增可为空的 `orders.sort` 字段和 `params` 表。`orders.on_chain_status` 保持 `LONGTEXT`，`ip_rate_whitelists.available` 沿用原有索引。服务不会创建或删除订单表的 `idx5` 和白名单表的 `idx3`。

服务会保留已有计费表、订单统计数据和 Kafka 相关字段。新版不再提供统计接口或推送 Kafka 消息。如果启动命令中使用了 `--use_kafka` 或 `--kafka_uri`，请移除这两个参数。

**上传密钥的选择**　若 `NO_FEE_API_KEY` 非空白，服务只接受这一把密钥。要让原调用方保持不变，可以将它设为客户端 `ARWEAVE_NO_FEE_API_KEY` 的值。若要继续使用多把旧密钥，请将其留空或不设置，服务会从原有 `api_keys` 表精确匹配，区分大小写。两种来源都不可用时，受保护的请求会被拒绝。新订单只记录密钥指纹，按密钥查询时也能找到原来使用同一密钥的订单。移除静态配置可能重新启用旧白名单中的密钥。回滚后，v1.0.19 无法按 API 密钥查到仅保存指纹的新订单。

**不兼容的变更**　旧环境变量 `NO_FEE` 和 `PAY` 不再生效。启动脚本中请移除 `--pay`。带币种的上传路径、费用估算、预付费密钥、充值、退款及 SDK 支付方法均已移除。仅在 `auto_api_keys` 中存在的密钥无法访问上传接口。历史订单字段仍可读取。默认打包标签仅包含应用及打包信息，额外标签可通过 `TAGS` 指定。

### 接入与查询

请在测试实例上运行示例。请求体直接发送 JSON，必填的 **查询参数** `Content-Type` 和其他查询参数都会成为签名标签。密钥只放在请求头中，跨主机调用请使用 HTTPS。

```sh
curl -fsS "$base/bundle/data?Content-Type=application/json" \
  -H "X-API-KEY: ${NO_FEE_API_KEY:?请设置客户端上传密钥}" \
  --data-binary '{"hello":"world"}'
```

成功时返回 HTTP 200 和 `{"itemId":"…","size":1234}`。与 v1.0.19 一致，`size` 是包含头部的签名后二进制字节数。文件可能在上链前就能读取。通过 `onChainStatus` 跟踪 `waiting`、`pending`、`success` 或 `failed` 状态。新订单保留 `paymentStatus=paid` 作为可以打包的兼容标记，服务不会向调用方扣款。

| 请求 | 行为 |
| --- | --- |
| `POST /bundle/data` | 服务端代签原始数据，要求 `X-API-KEY`，单次请求上限 1 GiB。 |
| `POST /bundle/tx` | 上传已签名的 ANS-104 二进制，请求头需包含 `Content-Type: application/octet-stream` 和 `X-API-KEY`。 |
| `POST /bundle/tx/signData` | 使用同一密钥鉴权，计算签名数据，不创建订单。 |
| `GET /bundle/orders` | 按 `X-API-KEY` 查询，默认 `cursorId=0&size=1000&sort=DESC`。使用 `sort=ASC` 可按 ID 升序排列。 |
| `GET /bundle/orders/:signer` | 按签名地址查询，含失败订单，按 ID 降序排列。默认 `cursorId=0&num=200`。 |
| `GET /bundle/tx/:itemId`、`GET /:id` | 读取元数据或下载内容。 |
| `GET /bundle/itemIds/:arId` | 列出打包交易对应的 Item ID。 |
| `POST /tx`、`POST /chunk` | 分别提交原生 Arweave 交易和数据分块。 |

两个订单接口均沿用 v1.0.19 的 JSON 字段，包含 `createdAt`、`updatedAt`、`signer` 和 `signType`，不返回 API 密钥、指纹或内部队列标记。翻页时，将上一页最后一条记录的 `id` 作为 `cursorId` 传入。

上传密钥保护打包提交和按密钥查询订单的接口。内容读取、原生网关和任务接口仍然开放，请在网络层限制访问范围。`AR_NODE` 也用于代理请求及 Manifest 查询。仅在允许联系其他节点时开启节点发现。

[Go 客户端](sdk/client.go) 可使用 `sdk.New(baseURL).SubmitNativeData(key, body, "application/json", nil)`。流式上传使用 `SubmitNativeDataStream`。本地签名时使用 `sdk.NewSDK(baseURL, signer)` 和 `SendData(data, key, options, false)`。升级旧 SDK 调用时请移除支付服务地址和币种参数。

### 测试与排错

- **HTTP 400，提示 `Wrong X-API-KEY`**　核对当前生效的密钥来源和反向代理是否转发请求头。缺少必填查询参数也会返回 400。
- **启动时提示 `fetch fee failed`**　检查 Arweave 节点的 `/info`、`/price/0`、`/price/1` 和 `/tx_anchor`。这里的价格是 Arweave 网络费用。
- **本地回归测试**　运行 `go test -run 'TestSelfHosted|TestLegacy|TestNativeUpload|TestSignedUpload|TestCreateS3Bucket|TestS3Credentials|TestS3PendingPages|TestUploadKey|TestWallet' ./...`。其他集成测试可能访问真实服务并提交交易。
