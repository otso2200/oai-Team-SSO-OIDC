package authorize

import "html/template"

var errorTemplate = template.Must(template.New("authorize_error").Parse(`<!doctype html>
<html lang="en">
  <head><meta charset="utf-8"><title>Authorization error</title></head>
  <body>
    <main>
      <h1>Unable to continue</h1>
      <p>{{.Message}}</p>
    </main>
  </body>
</html>`))

var loginTemplate = template.Must(template.New("authorize_login").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>授权登录</title>
  <style>
    *{box-sizing:border-box} body{margin:0;min-height:100vh;font-family:Inter,ui-sans-serif,system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;color:#1f2937;background:linear-gradient(135deg,#f6f9ff 0%,#eef4ff 55%,#f8fbff 100%);display:flex;flex-direction:column;overflow-x:hidden}.topbar{height:64px;background:#fff;border-bottom:1px solid #e5e7eb;display:flex;align-items:center;padding:0 28px}.brand{font-weight:700;color:#0f172a}.shell{flex:1;display:grid;place-items:center;padding:32px 16px}.card{width:min(440px,100%);background:#fff;border:1px solid #dbe4f0;border-radius:18px;box-shadow:0 24px 70px rgba(37,99,235,.14);padding:34px}.lock{width:48px;height:48px;border-radius:16px;margin:0 auto 18px;background:#2563eb;color:#fff;display:grid;place-items:center;font-size:24px}.card h1{font-size:24px;text-align:center;margin:0 0 8px}.subtitle{text-align:center;color:#64748b;margin:0 0 24px}.field{margin-bottom:16px}label{display:block;font-size:13px;font-weight:700;margin-bottom:7px}.email-row{display:grid;grid-template-columns:1fr 150px;gap:10px}input,select{width:100%;height:42px;border:1px solid #cbd5e1;border-radius:10px;padding:0 12px;background:#fff;color:#111827}input[readonly]{background:#f1f5f9;color:#475569}.passcode-row{display:flex;gap:8px}.toggle{width:48px;border:1px solid #cbd5e1;border-radius:10px;background:#fff;cursor:pointer}.turnstile-field{display:flex;justify-content:center;margin:18px 0}.primary{width:100%;height:44px;border:0;border-radius:10px;background:#2563eb;color:#fff;font-weight:700;cursor:pointer}.primary:hover{background:#1d4ed8}.message{border-radius:10px;background:#eff6ff;color:#1d4ed8;padding:10px 12px;margin-bottom:16px;font-size:14px}.footer{padding:18px;text-align:center;color:#64748b;font-size:13px}@media(max-width:520px){.topbar{padding:0 16px}.card{padding:24px}.email-row{grid-template-columns:1fr}}
  </style>
  {{if .EnableTurnstile}}<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer></script>{{end}}
</head>
<body>
  <header class="topbar"><div class="brand">OpenAI SSO</div></header>
  <main class="shell">
    <section class="card" aria-label="授权登录">
      <div class="lock" aria-hidden="true">🔒</div>
      <h1>授权访问</h1>
      <p class="subtitle">请使用已获批准的企业邮箱登录以继续。</p>
      {{if .Message}}<div class="message" role="alert">{{.Message}}</div>{{else}}<div class="message">请使用组织邮箱完成企业单点登录授权。</div>{{end}}
      <form method="post" action="/login">
        <input type="hidden" name="client_id" value="{{.Request.ClientID}}">
        <input type="hidden" name="redirect_uri" value="{{.Request.RedirectURI}}">
        <input type="hidden" name="response_type" value="{{.Request.ResponseType}}">
        <input type="hidden" name="scope" value="{{.Request.Scope}}">
        <input type="hidden" name="state" value="{{.Request.State}}">
        <input type="hidden" name="nonce" value="{{.Request.Nonce}}">
        <input type="hidden" name="login_hint" value="{{.Request.LoginHint}}">
        <div class="field">
          <label for="email_prefix">邮箱账号</label>
          <div class="email-row">
            {{if .EmailLocked}}
              <input id="email_prefix" name="email_prefix" value="{{.EmailPrefix}}" readonly aria-readonly="true">
              <input id="email_domain" name="email_domain" value="{{.EmailDomain}}" readonly aria-readonly="true">
            {{else}}
              <input id="email_prefix" name="email_prefix" value="{{.EmailPrefix}}" autocomplete="username" required>
              <select id="email_domain" name="email_domain">
                {{range .AllowedDomains}}<option value="{{.}}" {{if eq . $.EmailDomain}}selected{{end}}>{{.}}</option>{{end}}
              </select>
            {{end}}
          </div>
        </div>
        {{if .RequireLoginCode}}
        <div class="field">
          <label for="passcode">访问口令</label>
          <div class="passcode-row"><input id="passcode" name="passcode" type="password" autocomplete="one-time-code" required><button class="toggle" type="button" onclick="togglePasscode()" aria-label="显示或隐藏访问口令">👁</button></div>
        </div>
        {{end}}
        {{if .EnableTurnstile}}
        <div class="turnstile-field">
          <div class="cf-turnstile" data-sitekey="{{.TurnstileSiteKey}}"></div>
        </div>
        {{end}}
        <button class="primary" type="submit">授权登录</button>
      </form>
    </section>
  </main>
  <footer class="footer"><span>安全的 OIDC 授权</span></footer>
  <script>function togglePasscode(){const p=document.getElementById('passcode');if(!p)return;p.type=p.type==='password'?'text':'password';}</script>
</body>
</html>`))
