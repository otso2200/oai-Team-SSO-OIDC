# 从 0 开始配置 OpenAI Custom OIDC SSO 接入

本文档说明如何把本项目部署成一个轻量 OpenID Connect Provider，并在 OpenAI Business / Enterprise 管理后台配置 Custom OIDC SSO。

> 官方入口：OpenAI Help Center 的 ChatGPT Business SSO 文档集合见 <https://help.openai.com/en/collections/12276091-chatgpt-business-sso>。OpenAI 管理后台的字段名称可能随产品更新变化；本文以本项目实现和 OIDC 标准字段解释为准，实际填写时请以 OpenAI 控制台页面为准。

## 1. 你最终会得到什么

配置完成后，登录链路如下：

1. 用户访问 OpenAI / ChatGPT 工作区。
2. OpenAI 把用户重定向到本服务的 `/oauth2/authorize`。
3. 本服务展示登录页，校验邮箱域名、可选 Passcode、可选 Cloudflare Turnstile。
4. 本服务给 OpenAI 返回授权码。
5. OpenAI 调用本服务 `/oauth2/token` 换取 ID Token。
6. OpenAI 可调用 `/oauth2/userinfo` 获取用户资料。

本项目需要公开以下 OIDC 地址：

| 用途 | URL |
| --- | --- |
| Issuer | `https://你的SSO域名` |
| Discovery | `https://你的SSO域名/.well-known/openid-configuration` |
| JWKS | `https://你的SSO域名/.well-known/jwks.json` |
| Authorization | `https://你的SSO域名/oauth2/authorize` |
| Token | `https://你的SSO域名/oauth2/token` |
| Userinfo | `https://你的SSO域名/oauth2/userinfo` |

## 2. 前置条件

你需要先准备：

- 一个可公网访问的 HTTPS 域名，例如 `sso.example.com`。
- OpenAI Business / Enterprise 工作区管理员权限。
- 一台可运行 Docker Compose 的服务器。
- 允许访问 OpenAI 回调地址的网络环境。
- 一个或多个允许登录的企业邮箱域名，例如 `example.com`。

生产环境强烈建议：

- 使用 HTTPS，不要用纯 HTTP。
- 使用固定 RSA 私钥，不要每次重建容器都换 key。
- 不要把真实 `client_secret`、`login_code`、私钥提交到 Git。

## 3. 部署本项目

克隆仓库后，先准备运行目录：

```bash
git clone <your-repo-url> openai-team-sso-oidc
cd openai-team-sso-oidc
cp .env.example .env
cp data/tenants.example.yaml data/tenants.yaml
mkdir -p data secrets/oidc_secrets
chmod 700 data secrets/oidc_secrets
chmod 600 data/tenants.yaml
```

如果用 Docker Compose，推荐通过 helper 启动：

```bash
scripts/compose-up-as-creator.sh -d
```

这个脚本会把容器进程设置为当前启动用户；如果通过 `sudo` 启动，则使用 `SUDO_UID` / `SUDO_GID` 对应的原始用户。这样 `./data` 和 `./secrets/oidc_secrets` 不会变成只有 root 或镜像内固定 UID 才能读写。

## 4. 单租户配置方式

如果你只接一个 OpenAI 工作区和一个 SSO 域名，可以直接使用 `.env` 单租户模式。

`.env` 示例：

```env
PORT=8080
APP_PORT=8080
PUBLIC_ISSUER=https://sso.example.com
OIDC_CLIENT_ID=openai-business-client-id
OIDC_CLIENT_SECRET=replace-with-a-long-random-secret
OIDC_ALLOWED_REDIRECT_URIS=https://OPENAI_CALLBACK_URL_FROM_ADMIN_CONSOLE
ALLOWED_EMAIL_DOMAINS=example.com
OIDC_SIGNING_KEY_PATH=/app/secrets/oidc-signing-key.pem
OIDC_KEY_ID=example-main-key
OIDC_AUTO_GENERATE_SIGNING_KEY=true
LOCK_EMAIL_FROM_LOGIN_HINT=true
REQUIRE_LOGIN_CODE=true
LOGIN_CODE=plain:replace-with-login-passcode
ENABLE_TURNSTILE=false
CONFIG_FILE=
```

说明：

- `PUBLIC_ISSUER` 必须是用户和 OpenAI 都能访问的外部 HTTPS 地址。
- `OIDC_CLIENT_ID` 和 `OIDC_CLIENT_SECRET` 是你准备给 OpenAI 控制台填写的一组客户端凭据。
- `OIDC_ALLOWED_REDIRECT_URIS` 必须填 OpenAI 控制台展示的回调地址，必须精确匹配。
- `ALLOWED_EMAIL_DOMAINS` 只填裸邮箱域名，不要加 `@`、协议或路径。
- `LOGIN_CODE` 可选，但建议小团队部署时开启，作为额外访问口令。

## 5. 多租户配置方式

如果同一个服务要支持多个入站域名，例如：

- `sso-a.example.com` 对应 `team-a.com`
- `sso-b.example.com` 对应 `team-b.org`

请使用 `data/tenants.yaml`：

`.env` 中只保留：

```env
PORT=8080
APP_PORT=8080
CONFIG_FILE=/app/data/tenants.yaml
```

`data/tenants.yaml` 示例：

```yaml
server:
  port: "8080"
  default_host: "sso-a.example.com"

tenants:
  - name: "team-a"
    hosts:
      - "sso-a.example.com"
    public_issuer: "https://sso-a.example.com"
    oidc_client_id: "openai-team-a-client"
    oidc_client_secret: "replace-with-team-a-client-secret"
    oidc_allowed_redirect_uris:
      - "https://OPENAI_CALLBACK_URL_FOR_TEAM_A"
    allowed_email_domains:
      - "team-a.com"
    require_login_code: true
    login_code: "plain:replace-with-team-a-passcode"
    lock_email_from_login_hint: true
    enable_turnstile: false
    turnstile_site_key: ""
    turnstile_secret_key: ""
    oidc_signing_key_path: "/app/secrets/team-a-signing-key.pem"
    oidc_key_id: "team-a-key"
    oidc_auto_generate_signing_key: true
    oidc_auth_code_ttl: "5m"
    oidc_access_token_ttl: "1h"
    oidc_id_token_ttl: "1h"

  - name: "team-b"
    hosts:
      - "sso-b.example.com"
    public_issuer: "https://sso-b.example.com"
    oidc_client_id: "openai-team-b-client"
    oidc_client_secret: "replace-with-team-b-client-secret"
    oidc_allowed_redirect_uris:
      - "https://OPENAI_CALLBACK_URL_FOR_TEAM_B"
    allowed_email_domains:
      - "team-b.org"
    require_login_code: false
    login_code: ""
    lock_email_from_login_hint: true
    enable_turnstile: true
    turnstile_site_key: "0x4AAAA..."
    turnstile_secret_key: "0x4AAAA..."
    oidc_signing_key_path: "/app/secrets/team-b-signing-key.pem"
    oidc_key_id: "team-b-key"
    oidc_auto_generate_signing_key: true
    oidc_auth_code_ttl: "5m"
    oidc_access_token_ttl: "1h"
    oidc_id_token_ttl: "1h"
```

多租户模式的关键规则：

- 请求 `Host` 必须命中某个 tenant 的 `hosts`。
- 未知 Host 会被拒绝，不会自动落到默认租户。
- 每个 tenant 有独立 Discovery、JWKS、client secret、passcode、Turnstile、授权码和 access token store。
- `oidc_client_secret` 和 `login_code` 可以直接放在 `data/tenants.yaml`，但该文件必须保持私有。

## 6. 配置反向代理和 DNS

假设使用 Nginx，把 `sso.example.com` 转发到本服务：

```nginx
server {
    listen 443 ssl http2;
    server_name sso.example.com;

    ssl_certificate /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

重点是必须保留原始 `Host`：

```nginx
proxy_set_header Host $host;
```

多租户模式依赖 `Host` 匹配 tenant。如果反向代理把 Host 改成 `127.0.0.1`、容器名或内网地址，会导致 tenant 解析失败。

## 7. 启动并检查本服务

启动：

```bash
scripts/compose-up-as-creator.sh -d
```

查看日志：

```bash
docker compose logs -f oidc
```

检查健康状态：

```bash
curl -i https://sso.example.com/healthz
```

检查 Discovery：

```bash
curl -sS https://sso.example.com/.well-known/openid-configuration | jq .
```

你应该看到类似：

```json
{
  "issuer": "https://sso.example.com",
  "authorization_endpoint": "https://sso.example.com/oauth2/authorize",
  "token_endpoint": "https://sso.example.com/oauth2/token",
  "userinfo_endpoint": "https://sso.example.com/oauth2/userinfo",
  "jwks_uri": "https://sso.example.com/.well-known/jwks.json"
}
```

检查 JWKS：

```bash
curl -sS https://sso.example.com/.well-known/jwks.json | jq .
```

确认只出现公钥字段，不应出现私钥内容。

## 8. 在 OpenAI 管理后台创建 Custom OIDC SSO

进入 OpenAI 管理后台的 SSO / Authentication / Identity Provider 配置页面。具体菜单名称可能随 OpenAI 产品界面变化，请以官方帮助中心和当前控制台为准。

通常需要填写或确认这些字段：

| OpenAI 控制台字段 | 填写值 |
| --- | --- |
| Provider type | `OIDC` / `Custom OIDC` |
| Issuer | `https://sso.example.com` |
| Discovery URL | `https://sso.example.com/.well-known/openid-configuration` |
| Authorization endpoint | `https://sso.example.com/oauth2/authorize` |
| Token endpoint | `https://sso.example.com/oauth2/token` |
| Userinfo endpoint | `https://sso.example.com/oauth2/userinfo` |
| JWKS URL | `https://sso.example.com/.well-known/jwks.json` |
| Client ID | `.env` 的 `OIDC_CLIENT_ID`，或 tenant 的 `oidc_client_id` |
| Client Secret | `.env` 的 `OIDC_CLIENT_SECRET`，或 tenant 的 `oidc_client_secret` |
| Scopes | `openid email profile` |
| Response type | `code` |
| Subject / user identity | 通常使用 `sub`，邮箱使用 `email` claim |

如果 OpenAI 控制台先给你一个 Redirect / Callback URL，请复制它并填入：

单租户：

```env
OIDC_ALLOWED_REDIRECT_URIS=<OpenAI 控制台给出的回调 URL>
```

多租户：

```yaml
oidc_allowed_redirect_uris:
  - "<OpenAI 控制台给出的回调 URL>"
```

> 重要：Redirect URI 必须逐字匹配，包括协议、域名、路径和尾部斜杠。只要不一致，本服务会拒绝授权请求。

## 9. 测试登录

在 OpenAI 控制台保存配置后，先用测试登录入口验证。

预期行为：

1. 浏览器跳转到 `https://sso.example.com/oauth2/authorize?...`。
2. 页面显示本项目的授权登录页。
3. 如果 OpenAI 传入 `login_hint`，邮箱会自动预填。
4. 如果 `LOCK_EMAIL_FROM_LOGIN_HINT=true` 且域名被允许，邮箱字段会锁定。
5. 输入 Passcode 后点击授权。
6. 浏览器回到 OpenAI。

如果登录失败，先检查：

- OpenAI 控制台中的 issuer 是否和 `PUBLIC_ISSUER` / `public_issuer` 完全一致。
- OpenAI 控制台中的 client secret 是否和本项目配置一致。
- OpenAI 回调地址是否已加入 allowed redirect URI。
- 登录邮箱域名是否在 `ALLOWED_EMAIL_DOMAINS` / `allowed_email_domains` 内。
- 多租户部署时，访问 Host 是否命中正确 tenant。
- `/.well-known/jwks.json` 是否能从公网访问。

## 10. 常见问题

### 10.1 OpenAI 提示 issuer 不匹配

检查 Discovery 返回值：

```bash
curl -sS https://sso.example.com/.well-known/openid-configuration | jq .issuer
```

返回值必须和 OpenAI 控制台填写的 Issuer 完全一致。

### 10.2 Token 校验失败或签名失败

检查 JWKS：

```bash
curl -sS https://sso.example.com/.well-known/jwks.json | jq '.keys[0].kid'
```

它必须和 ID Token header 里的 `kid` 对应。生产环境请挂载 `/app/secrets`，避免重建容器后自动生成新私钥导致 OpenAI 缓存的 JWKS 与新 token 不一致。

### 10.3 一直提示 invalid_client

通常是 Client ID 或 Client Secret 不匹配：

- 单租户检查 `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET`。
- 多租户检查当前 Host 对应 tenant 的 `oidc_client_id` / `oidc_client_secret`。

不要把多个 OpenAI 工作区共用同一个 client secret，除非你明确知道风险并能接受。

### 10.4 邮箱域名不允许

本项目只允许配置中的邮箱域名登录：

- 单租户：`ALLOWED_EMAIL_DOMAINS`
- 多租户：`allowed_email_domains`

只填写裸域名，例如：

```text
example.com
```

不要写成：

```text
@example.com
https://example.com
user@example.com
```

### 10.5 多租户访问到了错误配置

多租户按 HTTP `Host` 选择 tenant。请检查：

```bash
curl -H 'Host: sso-a.example.com' http://127.0.0.1:8080/.well-known/openid-configuration
```

如果通过反向代理访问，请确认代理没有覆盖 Host。

## 11. 协议依据

本项目实现的是标准 OpenID Connect Authorization Code Flow 的最小子集。关键协议文档：

- OpenID Connect Discovery 1.0：`/.well-known/openid-configuration`、`issuer`、`authorization_endpoint`、`token_endpoint`、`jwks_uri` 等元数据字段。
- OpenID Connect Core 1.0：ID Token 中的 `iss`、`sub`、`aud`、`exp`、`iat`、`nonce`、`email` 等 claims。

项目当前支持：

- `response_type=code`
- `scope=openid email profile`
- RS256 ID Token 签名
- JWKS 公钥发布
- Bearer access token 查询 userinfo

