# qoder-go-proxy

> **状态：WIP / UNTESTED。** 本项目尚未经过真实 OpenCode Go 账号的端到端验证。
> 代码能编译、单元测试通过，但没有任何一次真实计费请求被跑通。请把它当作
> 可运行的草稿，而不是成品。

把 [OpenCode Go](https://opencode.ai/docs/go/) 接到 Qoder 的小型本地反向代理。

Qoder 的自定义 provider 不能加自定义请求头，而 OpenCode Go 要求每个请求带上
`x-opencode-session` 和一个非通用 SDK 名的 `User-Agent`。本代理就做这一件事：
在本地收 Qoder 的 OpenAI 兼容请求，补齐这两个头，原样转发到 Go 网关。

## 它做什么 / 不做什么

做：

- `POST /v1/chat/completions` → `<base>/openai/v1/chat/completions`，**请求体字节级透传**
  （包括多模态 `image_url` base64，代理不解析、不限制图片大小）
- 把 Qoder 的 `Session-Id` 头（会话 UUID）哈希成稳定的 `x-opencode-session: ses_...`
- 覆盖 `User-Agent: qoder-go-proxy/0.1.0`
- SSE 增量透传，边收边 flush，不改写帧
- `GET /v1/models`、`GET /v1/usage` 直通网关
- 可选本地鉴权（`QGP_PROXY_KEY`）与可选出口代理（`QGP_EGRESS`，支持 socks5h）

不做：

- 不做请求体改写、参数收敛、模型映射、账号池、OAuth、计费
- 不做 Responses / Anthropic / Gemini 协议翻译（Qoder 走的是 chat completions）

## 快速开始

```bash
export OPENCODE_API_KEY=oc_sk_...        # OpenCode Console 个人 API Key
# 可选
export QGP_PROXY_KEY=local-secret        # 给 /v1 加本地鉴权
export QGP_EGRESS=socks5h://127.0.0.1:7890
export QGP_PORT=32126

go run ./cmd/qoder-go-proxy
```

默认监听 `127.0.0.1:32126`，与 CodeBuddy 代理同端口，二者不要同时占用。

## 接到 Qoder

在 Qoder 里新增一个自定义 provider（OpenAI 兼容）：

| 字段 | 值 |
|------|-----|
| Base URL | `http://127.0.0.1:32126/v1` |
| API Key | 若设了 `QGP_PROXY_KEY` 就填它，否则随便填非空值 |
| Type / Protocol | `openai-compatible` / `openai` |
| Model | Go 名单里的模型 id，例如 `hy3`、`deepseek-v4.1-flash` |

模型 id 以 `GET /v1/models` 返回为准，直接用网关 id，不要加 `opencode-go/` 前缀。

多模态：把该模型的 `capabilities.vision` 设为 `true`，并选 Go 名单中标注 image
输入的模型（如 `grok-4.7`、`claude-haiku-5-5`、`gemini-4-argon`、`deepseek-v4.1-flash`）。

## 本地联调（不碰真实 key）

`tools/fake_go_endpoint.py` 是一个假 OpenCode Go 网关：它按真实网关的契约校验
`x-opencode-session`、`User-Agent`、`Authorization`，缺任一即返回 403，并把每次
请求的判定与收到的头写到 `fake_go_endpoint.log`。用它可以在**完全不联系真实
网关、不使用真实 key** 的前提下，验证 Qoder → 代理 → 上游这条链路的头是否齐全。

```bash
# 终端 1：假网关
python tools/fake_go_endpoint.py --port 32128

# 终端 2：代理指向假网关
QGP_PORT=32127 \
QGP_UPSTREAM_BASE=http://127.0.0.1:32128/inference/go \
OPENCODE_API_KEY=oc_sk_dev_fake \
go run ./cmd/qoder-go-proxy
```

Windows 上也可直接双击 `tools\dev-local.cmd`，它会同时拉起两者并打印 Qoder 配置。

Qoder provider 填 `http://127.0.0.1:32127/v1`，API Key 随便填非空值，模型选
`hy3` 或 `deepseek-v4.1-flash`。对话后查看 `fake_go_endpoint.log`：

- `"verdict": "allow"` 且头齐全 ⇒ 链路正常，可以换成真实 key 和真实网关
- `"verdict": "deny"` ⇒ 看 `reason` 定位缺哪个头

## 验证到什么程度

- `go build ./...`、`go vet ./...`、`go test ./...` 通过
- 单测覆盖：会话头映射与跨轮稳定性、请求体不变、SSE 透传、上游错误码与响应体透传、本地鉴权
- 假网关联调通过：模型目录、SSE 对话、多模态 `image_url` 请求体 282 字节原样送达、
  `x-opencode-session` 跨轮稳定、缺头被 403 拒绝
- **未做**：用真实 `oc_sk_` key 跑通一次真实对话与一张图片

## 配置项

| 环境变量 | 默认 | 说明 |
|----------|------|------|
| `OPENCODE_API_KEY` | 空 | 上游密钥，必填 |
| `QGP_UPSTREAM_BASE` | `https://opencode.ai/inference/go` | 网关根地址 |
| `QGP_HOST` / `QGP_PORT` | `127.0.0.1` / `32126` | 监听地址 |
| `QGP_PROXY_KEY` | 空 | 空=不校验本地请求 |
| `QGP_EGRESS` | 空 | 出口代理，`http(s)://` 或 `socks5(h)://` |

## 来源与许可

骨架（`internal/egress`、`internal/httputil`、`internal/sessionpin`、`internal/strutil`、
`internal/version`）fork 自 BSD-3-Clause 的
[`wnddd839/buddy-proxy`](https://github.com/wnddd839/buddy-proxy)，保留原版权声明。
上游业务逻辑已整体替换为 OpenCode Go，不包含 CodeBuddy / WorkBuddy 相关代码。
