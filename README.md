# qoder-shim-opencode-go

> **状态：0.3.0，已用真实 OpenCode Go 账号跑通端到端对话，并支持一键写入 Qoder 配置。**
> 真实 key 下多轮对话正常返回，prompt 缓存命中率实测 87%–97%；模型目录、PIN 锁定/解锁、
> dashboard、Qoder 一键接入（探测 → 选模型 → 写入 → 备份）均已验证。仍未实测的部分见文末「验证到什么程度」。

把 [OpenCode Go](https://opencode.ai/docs/go/) 接到 Qoder 的本地轻量 shim。

Qoder 的自定义 provider 不能加自定义请求头，而 OpenCode Go 要求每个请求带上
`x-opencode-session` 和一个非通用 SDK 名的 `User-Agent`。本 shim 在本地收
Qoder 的 OpenAI 兼容请求，补齐这两个头，原样转发到 Go 网关，并把上游 `usage`
里的缓存数据统计出来。

## 它做什么 / 不做什么

做：

- `POST /v1/chat/completions` → `<base>/openai/v1/chat/completions`，**请求体字节级透传**
  （包括多模态 `image_url` base64，不解析、不限制图片大小）
- 把 Qoder 的 `Session-Id` 头（会话 UUID）哈希成稳定的 `x-opencode-session: ses_...`
- 覆盖 `User-Agent: qoder-shim-opencode-go/0.3.0`
- SSE 增量透传，边收边 flush，不改写帧
- 解析上游 `usage`（JSON 体与 SSE 末帧），统计 prompt 缓存命中率
- `GET /v1/models`（公开，免本地密钥）、`GET /v1/usage` 直通网关
- **一键接入 Qoder**：探测 `~/.qoder-cn` / `~/.qoder`，把 Base URL、本地密钥、
  模型列表写进 Qoder 的 `settings.json`；按网关元数据填 `vision`、
  `thinking.supportedEffortLevels`、上下文与输出上限，写入前自动备份
- 内置 dashboard：概览、配置、模型目录、Qoder 接入、请求日志（含缓存命中率）

不做：

- 不做请求体改写、参数收敛、模型映射、账号池、OAuth、计费
- 不做 Responses / Anthropic / Gemini 协议翻译（Qoder 走的是 chat completions）

## 快速开始

```bash
go run ./cmd/qoder-shim-opencode-go
```

打开 <http://127.0.0.1:32130/dashboard>，在「配置」页填 OpenCode Go API Key 与网关地址。
**首次配置密钥时必须设置一个 PIN**：密钥用 PIN 派生（PBKDF2-HMAC-SHA256）的
AES-256-GCM 密钥加密后写入 `qgp-config.json`，**PIN 本身不落盘**。之后每次重启，
配置处于「锁定」状态，需在 dashboard 输入 PIN 解锁，解锁前转发请求返回 503。

这样拷走配置文件也拿不到明文 key。注意它挡不住运行期从本进程内存读取密钥的工具——
能读本进程内存的程序始终能拿到解密后的 key，这是任何本地驻留方案的边界。

首次运行若未配置 Key，环境变量会作为初始值兜底（`OPENCODE_API_KEY` 等），之后以文件为准。

## 接到 Qoder

### 一键接入（推荐）

打开 dashboard 的「Qoder 接入」页：选择检测到的 Qoder 安装（CN 版与国际版互不相通）、
勾选模型、点「写入 Qoder 配置」。写入前会自动备份为 `settings.json.bak-qgp-<时间>`。

写入的 provider 包含：

- `baseUrl`：本机 `/v1`（监听 `0.0.0.0` 时按 `127.0.0.1` 写）
- `apiKey`：dashboard 生成的本地访问密钥（`qgp_...`）。Qoder 对 provider key 不加密，
  所以它是明文；上游 OpenCode Key 仍只以 PIN 加密的密文保存在本 shim
- `models[]`：`contextWindow`、`maxOutputTokens`、`capabilities.vision`（取网关
  `modalities.input`）与 `capabilities.thinking`（取网关 `reasoning.effort`，只保留
  Qoder 接受的 `low/medium/high/xhigh/max`；同时写 `requiresBudgetForEnabled:false`，
  这样 Qoder 思考档位里会出现 `none`。实测网关只认 `reasoning_effort:"none"`，
  `enable_thinking:false` 会被忽略）
- 同一端口已有指向本 shim 的 provider 时原地更新，否则新增 `qoder-custom-opencode-go`

**写入前建议退出 Qoder，写入后重启 Qoder**：运行中的实例可能用内存里的旧配置覆盖该文件。
配置位置（Windows 的 home 是 `C:\Users\<user>`，Linux/macOS 是 `$HOME`）：

| 平台 | Qoder CN | Qoder 国际版 |
|------|----------|--------------|
| Windows | `%USERPROFILE%\.qoder-cn\settings.json` | `%USERPROFILE%\.qoder\settings.json` |
| Linux/macOS | `$HOME/.qoder-cn/settings.json` | `$HOME/.qoder/settings.json` |

也可用 `QODERCN_CONFIG_DIR` / `QODER_CONFIG_DIR` 覆盖（与 Qoder 运行时一致）。

### 手动配置（兜底）

在 Qoder 新增自定义 provider（OpenAI 兼容）：

| 字段 | 值 |
|------|-----|
| Base URL | `http://127.0.0.1:32130/v1` |
| API Key | 填 dashboard「配置」页里的本地访问密钥（`qgp_...`，首次设 PIN 自动生成，可复制） |
| Type / Protocol | `openai-compatible` / `openai` |
| Model | 网关模型 id，如 `hy3`、`deepseek-v4.1-flash`（以 dashboard「模型」页为准） |

多模态：把该模型 `capabilities.vision` 设为 `true`，并选网关标注 image 输入的模型。

## Dashboard

- **概览**：5 小时/周/月限额（来自网关 `/v1/usage`，60 秒缓存）、缓存命中率、成功/失败计数、最近请求（含每条 cached/输入）
- **配置**：API Key、PIN 解锁/设置、网关地址、超时、监听、本地访问密钥（首次设 PIN 自动随机生成，可复制/重新生成）、出口代理；含一键复制的 Qoder Base URL
- **模型**：网关实时目录（含视觉/上下文/输出上限）
- **Qoder 接入**：探测本机 Qoder 安装、勾选模型、一键写入 `settings.json`（自动备份，可原地更新）
- **请求日志**：最近 256 条，内存态，显示 `缓存/输入`、输出、状态

## 环境变量（仅首次初始化）

| 变量 | 说明 |
|------|------|
| `OPENCODE_API_KEY` | 初始上游密钥 |
| `QGP_UPSTREAM_BASE` | 初始网关地址 |
| `QGP_PROXY_KEY` / `QGP_EGRESS` / `QGP_HOST` / `QGP_PORT` | 初始值 |
| `QGP_CONFIG` | 配置文件路径（默认同可执行文件目录） |

## 本地联调（不碰真实 key）

`tools/fake_go_endpoint.py` 按真实网关契约校验三个头，缺任一即 403，并把每次请求
写入 `fake_go_endpoint.log`。用它可在**完全不联系真实网关**的前提下验证链路。

```bash
# 终端 1：假网关
python tools/fake_go_endpoint.py --port 32128
# 终端 2：shim 指向假网关
QGP_PORT=32127 QGP_UPSTREAM_BASE=http://127.0.0.1:32128/inference/go \
  QGP_API_KEY=dev python -c "import shim" 2>/dev/null || true
```

Windows 可双击 `tools\dev-local.cmd`。随后 dashboard 的「请求日志」应出现 `200`
且 `fake_go_endpoint.log` 里每条都是 `"verdict": "allow"`。

## 构建 dashboard

```bash
cd web && bun install && bun run build   # 输出到 internal/server/dist/index.html
go build ./...
```

## 验证到什么程度

已验证：

- `go build` / `go vet` / `go test` 通过；linux/amd64、linux/arm64、linux/386、
  windows/amd64、darwin/arm64 交叉编译通过（纯标准库，无平台专属代码）
- 单测：会话头映射与跨轮稳定、请求体不变、SSE 透传、错误透传、本地鉴权、
  设置掩码往返、usage 解析（含 >64KB 长流末帧）、命中率计算；Qoder 配置合并、
  已有 provider 复用、非法 JSON 不覆盖、能力字段映射
- **真实 key 端到端**：Qoder → shim → OpenCode Go，多轮对话 200；模型目录 36 个；
  实测缓存命中率 87.5%（单轮最高 96.8%）
- 假网关：头契约（缺 session/UA/鉴权即 403）、多模态请求体逐字节原样、session 稳定
- PIN 加密：磁盘无明文 key、重启锁定、错 PIN 401、对 PIN 解锁、自动随机本地密钥
- Dashboard：概览/配置/模型/Qoder 接入/日志实机渲染，配置落盘与热生效
- **Qoder 一键接入**：探测 CN/国际版目录、按网关目录生成 vision/思考档位、
  合并写入并备份、已有同端口 provider 原地更新；浏览器里实际点击写入并核对落盘结果

尚未实测：

- 真实 key 下的**图片多模态**（仅假网关验证了请求体透传）
- **子代理**请求：代码分析确认继承父会话 session id（同一 `x-opencode-session`），
  但未在真实链路上跑子代理任务实测
- 一键写入后由 **Qoder 本体加载新 provider**：schema 取自本机运行时校验逻辑，
  写入文件已验证，但尚未重启 Qoder 实测模型选择器渲染
- Linux 上仅交叉编译，未在 Linux 实机运行

## 来源与许可

骨架（`internal/egress`、`internal/httputil`、`internal/sessionpin`、`internal/strutil`、
`internal/version`）及 dashboard 设计语言 fork 自 BSD-3-Clause 的
[`wnddd839/buddy-proxy`](https://github.com/wnddd839/buddy-proxy)，保留原版权声明。
上游业务逻辑已整体替换为 OpenCode Go，不含 CodeBuddy / WorkBuddy 相关代码。
