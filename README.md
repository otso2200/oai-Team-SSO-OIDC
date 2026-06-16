# OpenaiTemsSsoOidc

OpenaiTemsSsoOidc 是一个面向 **OpenAI Business Custom OIDC SSO** 的轻量级 OpenID Connect Provider。

它的目标是用尽量少的组件完成最基础的企业登录链路：OpenAI 把用户重定向到本服务，服务校验邮箱域名和可选的登录口令，然后返回 OIDC 兼容的授权码、Access Token、ID Token 和用户信息。

## 友链
- [Linux.do](https://Linux.do)

## 功能概览

- 支持 `/.well-known/openid-configuration` Discovery 元数据
- 支持 `/.well-known/jwks.json` 公钥发布
- 支持 `/oauth2/authorize` 登录入口
- 支持 `/oauth2/token` 授权码换取 Token
- 支持 `/oauth2/userinfo` 用户信息查询
- 支持 `login_hint` / `email` / `username` 预填邮箱
- 支持登录提示锁定邮箱前缀和域名
- 支持白名单邮箱域名校验
- 支持可选登录口令（Passcode）
- 支持可选 Cloudflare Turnstile 人机验证

## 从 0 配置 OpenAI SSO

如果你是第一次把本项目接入 OpenAI Business / Enterprise Custom OIDC SSO，建议先阅读完整教程：

- [`docs/openai-custom-oidc-sso-setup.md`](docs/openai-custom-oidc-sso-setup.md)

该教程覆盖域名、Docker 部署、单租户/多租户配置、OpenAI 管理后台字段、回调地址、登录测试和常见故障排查。

## 运行前准备

1. 复制环境变量模板：

   ```bash
   cp .env.example .env
   ```

   说明：Docker Compose 会通过 `env_file: .env` 读取该文件；如果直接用 `go run` 本地启动，请先把 `.env` 中的变量导入当前 Shell。

2. 准备 RSA 签名私钥：

   - 生产环境建议手动提供固定私钥
   - 默认会在找不到私钥时自动生成到 `OIDC_SIGNING_KEY_PATH`
   - 如需强制使用已存在私钥，可设置 `OIDC_AUTO_GENERATE_SIGNING_KEY=false`

3. 确认以下关键配置已经设置：

   - `PUBLIC_ISSUER`
   - `OIDC_CLIENT_ID`
   - `OIDC_CLIENT_SECRET`
   - `OIDC_ALLOWED_REDIRECT_URIS`
   - `ALLOWED_EMAIL_DOMAINS`
   - `OIDC_SIGNING_KEY_PATH`

## 配置说明

### 配置模式选择

本项目支持两种运行模式：

| 模式 | 适用场景 | 配置入口 | Secret 保存位置 |
| --- | --- | --- | --- |
| 单租户 `.env` 模式 | 一个 SSO 域名接一个 OpenAI 工作区 | `.env` | `.env` 中的 `OIDC_CLIENT_SECRET` / `LOGIN_CODE` |
| 多租户 YAML 模式 | 同一服务按不同 Host 接多个 OpenAI 工作区或多套邮箱域名 | `.env` 设置 `CONFIG_FILE=/app/data/tenants.yaml` | `data/tenants.yaml` 中的 `oidc_client_secret` / `login_code` |

未设置 `CONFIG_FILE` 时，服务使用单租户 `.env` 模式；设置后，服务会按请求 `Host` 从 YAML 中选择对应租户。

### 必填配置

| 变量 | 说明 | 示例 |
| --- | --- | --- |
| `PUBLIC_ISSUER` | 对外暴露的 OIDC Issuer 地址，必须是可访问的完整 URL | `http://localhost:8080` |
| `OIDC_CLIENT_ID` | OpenAI OIDC Client ID | `openai-business-client-id` |
| `OIDC_CLIENT_SECRET` | OpenAI OIDC Client Secret | `change-me-client-secret` |
| `OIDC_ALLOWED_REDIRECT_URIS` | 允许的回调地址，多个地址用英文逗号分隔 | `https://example.openai.com/oidc/callback,http://127.0.0.1:3000/callback` |
| `ALLOWED_EMAIL_DOMAINS` | 允许登录的邮箱域名，多个域名用英文逗号分隔 | `example.com,example.org` |
| `OIDC_SIGNING_KEY_PATH` | OIDC 签名私钥路径 | `./secrets/oidc-signing-key.pem` |

### 可选配置

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | 服务监听端口 |
| `APP_PORT` | `8080` | 仅供 Docker Compose 做宿主机端口映射使用，应用本身不会读取 |
| `APP_UID` / `APP_GID` | `10001` | 仅供 Docker Compose 设置容器运行用户；建议通过 `scripts/compose-up-as-creator.sh` 自动导出 |
| `CONFIG_FILE` | 空 | 设置为 `/app/data/tenants.yaml` 时，从私有 YAML 文件加载多租户配置 |
| `LOCK_EMAIL_FROM_LOGIN_HINT` | `true` | 命中支持的 login hint 时，是否锁定邮箱输入 |
| `REQUIRE_LOGIN_CODE` | `false` | 是否启用登录口令 |
| `LOGIN_CODE` | 空 | `REQUIRE_LOGIN_CODE=true` 时必须提供；支持明文、`plain:`、`bcrypt:`、原始 bcrypt、`sha256:`、`sha512:` |
| `LOGIN_CODE_BCRYPT_HASH` | 空 | 旧版兼容变量；仅当 `LOGIN_CODE` 为空时作为原始 bcrypt 值读取 |
| `ENABLE_TURNSTILE` | `false` | 是否启用 Cloudflare Turnstile 小组件与服务端校验 |
| `TURNSTILE_SITE_KEY` | 空 | Cloudflare Turnstile 站点密钥；`ENABLE_TURNSTILE=true` 时必须提供 |
| `TURNSTILE_SECRET_KEY` | 空 | Cloudflare Turnstile 服务端 Siteverify 密钥；`ENABLE_TURNSTILE=true` 时必须提供 |
| `OIDC_KEY_ID` | `openai-tems-sso-oidc` | JWKS 中使用的 `kid` |
| `OIDC_AUTO_GENERATE_SIGNING_KEY` | `true` | 找不到签名私钥时是否自动生成；设为 `false` 可强制要求文件已存在 |
| `OIDC_AUTH_CODE_TTL` | `5m` | 授权码有效期 |
| `OIDC_ACCESS_TOKEN_TTL` | `1h` | Access Token 有效期 |
| `OIDC_ID_TOKEN_TTL` | `1h` | ID Token 有效期 |

### 登录行为说明

- 当 OpenAI 传入支持的 `login_hint`、`email` 或 `username` 参数时，页面会预填邮箱身份。
- 当 `LOCK_EMAIL_FROM_LOGIN_HINT=true` 且 hint 里的域名在白名单内时，前端会锁定邮箱前缀和域名，用户无法在浏览器里修改。
- 服务端仍然会再次校验邮箱域名，即使前端被篡改也不会绕过限制。
- 如果启用了登录口令，必须同时提供 `LOGIN_CODE`。支持直接明文值、`plain:<明文>`、`bcrypt:<bcrypt hash>`、原始 bcrypt hash、`sha256:<hex>` 或 `sha512:<hex>`；旧变量 `LOGIN_CODE_BCRYPT_HASH` 仍兼容。
- 只有当 `ENABLE_TURNSTILE=true` 时，登录页才会渲染 Turnstile 小组件，并在创建授权码前通过 Cloudflare Siteverify API 校验 `cf-turnstile-response`。

### 登录口令配置示例

最简单的本地/内网部署可以直接使用明文：

```env
REQUIRE_LOGIN_CODE=true
LOGIN_CODE=plain:123456
```

也可以省略 `plain:` 前缀，未识别为 hash 格式时会按明文处理：

```env
REQUIRE_LOGIN_CODE=true
LOGIN_CODE=123456
```

生产环境更建议使用 bcrypt：

```bash
htpasswd -bnBC 12 "" "123456" | tr -d ':\n'
```

然后写入：

```env
REQUIRE_LOGIN_CODE=true
LOGIN_CODE=bcrypt:$2y$12$...
```

如需使用摘要 hash，填入 passcode 的十六进制摘要：

```env
LOGIN_CODE=sha256:<64位hex>
LOGIN_CODE=sha512:<128位hex>
```

兼容旧配置时，也可以继续使用：

```env
LOGIN_CODE_BCRYPT_HASH=$2a$...
```

注意：如果同时设置了 `LOGIN_CODE` 和 `LOGIN_CODE_BCRYPT_HASH`，优先使用 `LOGIN_CODE`。

### 多租户 YAML 配置示例

单租户部署可以继续只使用 `.env`。如果需要按 Host 区分多个 OpenAI Business OIDC 租户，可把私有配置放到 `data/tenants.yaml`，并在容器环境中设置：

```env
CONFIG_FILE=/app/data/tenants.yaml
```

仓库提供了可提交的结构模板：`data/tenants.example.yaml`。部署时建议复制后再填写真实值：

```bash
cp data/tenants.example.yaml data/tenants.yaml
chmod 600 data/tenants.yaml
```

`data/tenants.yaml` 可以直接保存每个租户的 `oidc_client_secret` 与 `login_code`，例如 `plain:change-me-login-code`。该文件默认仍被 `.gitignore` 忽略，避免把真实密钥、登录口令或私钥路径对应的敏感文件提交到仓库。示例里的签名私钥路径使用容器内路径 `/app/secrets/*.pem`，对应 Compose 挂载目标 `/app/secrets`。

常用字段如下：

| YAML 字段 | 必填 | 说明 |
| --- | --- | --- |
| `server.port` | 否 | 服务监听端口；为空时回退到 `PORT` 或 `8080` |
| `server.default_host` | 否 | 默认租户 Host；为空时使用第一个 tenant 的第一个 host |
| `tenants[].name` | 建议 | 租户名称，只用于识别和报错 |
| `tenants[].hosts` | 是 | 入站 Host 列表；服务按请求 `Host` 选择租户 |
| `tenants[].public_issuer` | 是 | 该租户对外 issuer，必须是完整 HTTPS URL |
| `tenants[].oidc_client_id` | 是 | 填入 OpenAI 管理后台的 Client ID |
| `tenants[].oidc_client_secret` | 是 | 填入 OpenAI 管理后台的 Client Secret |
| `tenants[].oidc_allowed_redirect_uris` | 是 | OpenAI 管理后台给出的 Callback / Redirect URL，必须精确匹配 |
| `tenants[].allowed_email_domains` | 是 | 允许登录的裸邮箱域名列表 |
| `tenants[].require_login_code` | 否 | 是否要求本项目登录页输入 Passcode |
| `tenants[].login_code` | 条件必填 | `require_login_code=true` 时必填；支持 `plain:`、`bcrypt:`、`sha256:`、`sha512:` |
| `tenants[].enable_turnstile` | 否 | 是否启用 Cloudflare Turnstile |
| `tenants[].turnstile_site_key` / `turnstile_secret_key` | 条件必填 | `enable_turnstile=true` 时必须同时提供 |
| `tenants[].oidc_signing_key_path` | 是 | RSA 私钥路径，容器内建议使用 `/app/secrets/*.pem` |
| `tenants[].oidc_key_id` | 否 | JWKS 和 ID Token header 使用的 `kid` |

多租户部署时需要特别检查：未知 Host 应被拒绝；Discovery 与 JWKS 应按当前 Host 返回租户专属 issuer 和 `kid`；授权码、Access Token、Client Secret 与 Passcode 不应跨租户复用。

完整从 0 配置流程见 [`docs/openai-custom-oidc-sso-setup.md`](docs/openai-custom-oidc-sso-setup.md)。

### Cloudflare Turnstile 配置示例

在 Cloudflare 控制台创建 Turnstile widget 后，把开关、站点密钥和服务端密钥写入 `.env`：

```env
ENABLE_TURNSTILE=true
TURNSTILE_SITE_KEY=0x4AAAA...
TURNSTILE_SECRET_KEY=0x4AAAA...
```

关闭或临时回滚时设置：

```env
ENABLE_TURNSTILE=false
```

按 Cloudflare Turnstile 文档，页面加载 `https://challenges.cloudflare.com/turnstile/v0/api.js` 后，`cf-turnstile` 小组件会在表单提交时产生 `cf-turnstile-response`。服务端必须把该 token 连同 `TURNSTILE_SECRET_KEY` 发送到 Siteverify 接口校验，只有 `success=true` 才能继续登录。Turnstile token 有有效期且一次性使用，所以本服务会在创建 OIDC 授权码前立即校验。

当 `ENABLE_TURNSTILE=true` 时，`TURNSTILE_SITE_KEY` 与 `TURNSTILE_SECRET_KEY` 必须同时提供；当开关为 `false` 时，这两个 key 可以留空，也不会渲染小组件或执行服务端校验。

## 本地运行

本服务通过系统环境变量读取配置，不会在代码里自动加载 `.env`。如果使用 `.env` 本地启动，可以执行：

```bash
set -a
source .env
set +a
go run ./cmd/server
```

启动后可访问：

- `GET /healthz`
- `GET /.well-known/openid-configuration`
- `GET /.well-known/jwks.json`
- `GET /oauth2/authorize`

验证示例：

```bash
curl -sS http://localhost:8080/.well-known/openid-configuration
```

## Docker 镜像打包

项目已经提供 `Dockerfile`，可以直接构建运行。

### 镜像仓库

默认使用 GitHub Container Registry（GHCR）作为镜像源：

```text
ghcr.io/otso2200/oai-team-sso-oidc:latest
```

### 自动发布镜像

仓库包含 GitHub Actions workflow：`.github/workflows/docker-publish.yml`。

触发方式：

- 推送到 `main`：自动构建并发布 `latest`、`main`、`sha-*` 标签
- 推送 `v*.*.*` tag：自动发布版本标签，例如 `v1.0.0`、`1.0.0`、`1.0`
- 手动触发 `workflow_dispatch`

该 workflow 使用 `GITHUB_TOKEN` 登录 GHCR，需要仓库 Actions 权限允许写入 Packages。

### 手动构建镜像

支持 amd64 / arm64 的多架构镜像时，可以使用 `buildx`：

```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t ghcr.io/otso2200/oai-team-sso-oidc:latest \
  --push .
```

如果只需要本机架构的本地镜像，也可以继续使用：

```bash
docker build -t openai-team-sso-oidc:latest .
```

### 运行镜像

```bash
docker run -d \
  --name openai-team-sso-oidc \
  --env-file .env \
  -p 8080:8080 \
  -v "$PWD/secrets/oidc_secrets:/app/secrets" \
  -v "$PWD/data:/app/data" \
  ghcr.io/otso2200/oai-team-sso-oidc:latest
```

说明：

- `--env-file .env` 会把运行所需环境变量注入容器。
- `-v "$PWD/secrets/oidc_secrets:/app/secrets"` 用于持久化 OIDC 签名私钥。
- `-v "$PWD/data:/app/data"` 用于挂载私有 `data/tenants.yaml` 多租户配置。
- 默认启用 `OIDC_AUTO_GENERATE_SIGNING_KEY=true`，服务首次启动时会自动生成私钥到该路径。

## Docker Compose 部署

仓库内已经提供 `docker-compose.yml`，适合直接用于本地部署或单机部署。

### 启动

推荐使用仓库 helper 启动。它会先导出 `APP_UID` 与 `APP_GID`，再执行 `docker compose up`，让容器进程以当前用户运行；如果通过 `sudo` 调用，则优先使用 `SUDO_UID` / `SUDO_GID` 对应的原始用户，避免 `/app/data` 与 `/app/secrets` 的宿主机 bind mount 变成 root 才能读写。

```bash
scripts/compose-up-as-creator.sh -d --build
```

也可以手动设置后启动：

```bash
APP_UID=$(id -u) APP_GID=$(id -g) docker compose up -d --build
```

### 查看日志

```bash
docker compose logs -f oidc
```

### 停止

```bash
docker compose down
```

### Compose 配置要点

- `APP_PORT` 控制宿主机暴露端口。
- `PORT` 控制容器内服务监听端口。
- `./secrets/oidc_secrets` 绑定到 `/app/secrets`，用于持久化签名私钥；容器会按 `APP_UID:APP_GID` 运行以保留宿主机读写权限。
- `./data` 绑定到 `/app/data`，用于保存私有 `tenants.yaml` 等数据文件；真实 `data/tenants.yaml` 默认不提交，示例文件 `data/tenants.example.yaml` 可提交。
- Compose 默认拉取 `ghcr.io/otso2200/oai-team-sso-oidc:latest`；如需使用自定义镜像，可设置 `OIDC_IMAGE=your-image:tag`。
- Compose 会通过 `env_file: ${ENV_FILE:-.env}` 把环境变量文件注入容器，默认读取 `.env`，所以请先复制并修改 `.env.example`。
- `APP_UID` / `APP_GID` 只影响 Compose 的 `user:` 字段；推荐由 `scripts/compose-up-as-creator.sh` 从 `SUDO_UID` / `SUDO_GID` 或当前 `id` 自动推导。
- 如需仅检查 Compose 语法，可执行：`ENV_FILE=.env.example docker compose config`。

## OpenAI 管理后台配置

在 OpenAI Admin Portal 的 **Custom OIDC** 配置里，通常需要填写以下值：

| Portal 项 | 配置值 |
| --- | --- |
| Issuer | `PUBLIC_ISSUER` |
| Discovery URL | `PUBLIC_ISSUER` + `/.well-known/openid-configuration` |
| Authorization endpoint | `PUBLIC_ISSUER` + `/oauth2/authorize` |
| Token endpoint | `PUBLIC_ISSUER` + `/oauth2/token` |
| Userinfo endpoint | `PUBLIC_ISSUER` + `/oauth2/userinfo` |
| JWKS URL | `PUBLIC_ISSUER` + `/.well-known/jwks.json` |
| Client ID | `OIDC_CLIENT_ID` |
| Client Secret | `OIDC_CLIENT_SECRET` |
| Scopes | `openid email profile` |

## 部署建议

- `PUBLIC_ISSUER` 必须和真实对外访问地址一致，不能只写容器内地址。
- `OIDC_ALLOWED_REDIRECT_URIS` 必须精确匹配 OpenAI 回调地址。
- `ALLOWED_EMAIL_DOMAINS` 请只填写裸域名，例如 `example.com`。
- 生产环境请使用固定且持久化的 RSA 私钥；如果使用自动生成，务必挂载持久化 `OIDC_SIGNING_KEY_PATH` 所在目录。
- 不要把 `OIDC_CLIENT_SECRET`、Passcode、授权码、Access Token 或 ID Token 写入日志或提交到仓库。
- 如果启用 Turnstile，请确认登录页可加载 `https://challenges.cloudflare.com/turnstile/v0/api.js`，且服务端可访问 Cloudflare Siteverify API。需要临时回滚时优先设置 `ENABLE_TURNSTILE=false`。

## 目录说明

- `cmd/server`：服务入口
- `internal/config`：环境变量解析
- `internal/discovery`：OIDC Discovery
- `internal/jwks`：JWKS 发布
- `internal/authorize`：授权与登录页
- `internal/oidc`：Token 和 Claims 处理
- `internal/session`：内存授权码/Token 存储

## 快速检查

```bash
go test ./...
curl -sS http://localhost:8080/healthz
```

## 开源协议

本项目采用 Apache License 2.0。详见仓库根目录 `LICENSE`。

## 致谢 🙏
感谢 [Linux.do](https://linux.do) 社区成员的讨论、反馈、建议与支持