# qoder-shim-opencode-go

> **状态：WIP / UNTESTED。** 尚未用真实 OpenCode Go 账号跑通端到端计费请求。
> 代码可编译、单测通过、已用假网关验证头链路，但真实 key 的对话与图片未验证。

把 [OpenCode Go](https://opencode.ai/docs/go/) 接到 Qoder 的本地轻量 shim。

Qoder 的自定义 provider 不能加自定义请求头，而 OpenCode Go 要求每个请求带上
`x-opencode-session` 和一个非通用 SDK 名的 `User-Agent`。本 shim 在本地收
Qoder 的 OpenAI 兼容请求，补齐这两个头，原样转发到 Go 网关。

## 它做什么 / 不做什么

做：

- `POST /v1/chat/completions` → `<base>/openai/v1/chat/completions`，**请求体字节级透传**
  （包括多模态 `image_url` base64，不解析、不限制图片大小）
- 把 Qoder 的 `Session-Id` 头（会话 UUID）哈希成稳定的 `x-opencode-session: ses_...`
- 覆盖 `User-Agent: qoder-shim-opencode-go/0.1.0`
- SSE 增量透传，边收边 flush，不改写帧
- `GET /v1/models`、`GET /v1/usage` 直通网关
- 内置 dashboard：配置、状态、请求日志、模型目录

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

在 Qoder 新增自定义 provider（OpenAI 兼容）：

| 字段 | 值 |
|------|-----|
| Base URL | `http://127.0.0.1:32130/v1` |
| API Key | 填 dashboard「配置」页里的本地访问密钥（`qgp_...`，首次设 PIN 自动生成，可复制） |
| Type / Protocol | `openai-compatible` / `openai` |
| Model | 网关模型 id，如 `hy3`、`deepseek-v4.1-flash`（以 dashboard「模型」页为准） |

多模态：把该模型 `capabilities.vision` 设为 `true`，并选网关标注 image 输入的模型。

## Dashboard

- **概览**：上游/监听/成功/失败计数、最近请求
- **配置**：API Key、PIN 解锁/设置、网关地址、超时、监听、本地访问密钥（首次设 PIN 自动随机生成，可复制/重新生成）、出口代理；含一键复制的 Qoder Base URL
- **模型**：网关实时目录（含视觉/上下文/输出上限）
- **请求日志**：最近 256 条，内存态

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

- `go build` / `go vet` / `go test` 通过
- 单测：会话头映射与跨轮稳定、请求体不变、SSE 透传、错误透传、本地鉴权、设置掩码往返
- 假网关端到端：模型目录、SSE 对话、多模态 282 字节原样、session 跨轮稳定、缺头 403
- Dashboard：概览/配置/模型/日志四页实机渲染验证，配置落盘与热生效验证
- **未做**：真实 `oc_sk_` key 的对话与图片

## 来源与许可

骨架（`internal/egress`、`internal/httputil`、`internal/sessionpin`、`internal/strutil`、
`internal/version`）及 dashboard 设计语言 fork 自 BSD-3-Clause 的
[`wnddd839/buddy-proxy`](https://github.com/wnddd839/buddy-proxy)，保留原版权声明。
上游业务逻辑已整体替换为 OpenCode Go，不含 CodeBuddy / WorkBuddy 相关代码。
