package webui

import (
	"html"
	"strings"
)

// Page returns a small self-contained HTML UI for the backend.
func Page(route string) string {
	switch strings.ToLower(strings.TrimSpace(route)) {
	case "admin":
		return shell("RP Backend Admin", adminPanel())
	case "user":
		return shell("RP Backend User", userPanel())
	default:
		return shell("RP Backend", landingPanel())
	}
}

func shell(title, body string) string {
	template := `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>{{TITLE}}</title>
  <style>
    :root {
      color-scheme: dark;
      --bg: #0b1020;
      --panel: rgba(17, 24, 39, 0.86);
      --panel-strong: rgba(15, 23, 42, 0.96);
      --text: #e5eefb;
      --muted: #93a4bf;
      --line: rgba(148, 163, 184, 0.22);
      --accent: #8b5cf6;
      --accent-2: #22c55e;
      --danger: #ef4444;
      --shadow: 0 24px 80px rgba(0, 0, 0, 0.32);
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      font-family: Inter, Segoe UI, Arial, sans-serif;
      background:
        radial-gradient(circle at top left, rgba(139, 92, 246, 0.24), transparent 30%),
        radial-gradient(circle at top right, rgba(34, 197, 94, 0.14), transparent 28%),
        linear-gradient(180deg, #050816 0%, #0b1020 100%);
      color: var(--text);
    }
    a { color: inherit; text-decoration: none; }
    .wrap { max-width: 1220px; margin: 0 auto; padding: 28px; }
    .hero {
      display: grid; gap: 14px;
      grid-template-columns: 1.2fr 0.8fr;
      align-items: stretch;
      margin-bottom: 20px;
    }
    .panel {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 22px;
      box-shadow: var(--shadow);
      backdrop-filter: blur(14px);
      padding: 22px;
    }
    .panel strong { color: #fff; }
    .title { font-size: 34px; line-height: 1.1; margin: 0 0 10px; }
    .subtitle { color: var(--muted); margin: 0; line-height: 1.6; }
    .chips { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 18px; }
    .chip {
      padding: 8px 12px;
      border-radius: 999px;
      border: 1px solid var(--line);
      background: rgba(255,255,255,0.04);
      color: var(--muted);
      font-size: 13px;
    }
    .grid {
      display: grid;
      gap: 16px;
      grid-template-columns: repeat(12, minmax(0, 1fr));
      align-items: start;
    }
    .col-7 { grid-column: span 7; }
    .col-5 { grid-column: span 5; }
    .col-12 { grid-column: span 12; }
    .stack { display: grid; gap: 14px; }
    .row { display: flex; gap: 10px; flex-wrap: wrap; align-items: center; }
    .btn {
      border: 0;
      border-radius: 14px;
      padding: 11px 15px;
      font-weight: 700;
      cursor: pointer;
      color: #0b1020;
      background: linear-gradient(135deg, #a78bfa, #22c55e);
    }
    .btn.secondary { color: var(--text); background: rgba(255,255,255,0.07); border: 1px solid var(--line); }
    .btn.danger { color: #fff; background: linear-gradient(135deg, #fb7185, #ef4444); }
    .field {
      display: grid;
      gap: 6px;
      margin-bottom: 12px;
    }
    .field label { font-size: 13px; color: var(--muted); }
    input, textarea, select {
      width: 100%;
      border-radius: 14px;
      border: 1px solid var(--line);
      background: var(--panel-strong);
      color: var(--text);
      padding: 12px 14px;
      outline: none;
    }
    textarea { min-height: 104px; resize: vertical; }
    .muted { color: var(--muted); }
    .card {
      border: 1px solid var(--line);
      background: rgba(255,255,255,0.03);
      border-radius: 18px;
      padding: 16px;
    }
    .card h3, .card h4 { margin: 0 0 8px; }
    .list { display: grid; gap: 10px; }
    .item {
      border: 1px solid var(--line);
      border-radius: 16px;
      background: rgba(255,255,255,0.04);
      padding: 12px 14px;
    }
    .item small { color: var(--muted); }
    .status {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      border-radius: 999px;
      border: 1px solid var(--line);
      background: rgba(255,255,255,0.05);
    }
    .status-dot {
      width: 10px;
      height: 10px;
      border-radius: 999px;
      background: var(--danger);
    }
    .status.ok .status-dot { background: var(--accent-2); }
    pre {
      margin: 0;
      white-space: pre-wrap;
      word-break: break-word;
      color: #dbeafe;
      background: rgba(2, 6, 23, 0.55);
      border: 1px solid var(--line);
      border-radius: 16px;
      padding: 14px;
      min-height: 72px;
    }
    @media (max-width: 960px) {
      .hero, .col-7, .col-5 { grid-template-columns: 1fr; grid-column: span 12; }
    }
  </style>
</head>
<body>
  <div class="wrap">
    {{BODY}}
  </div>
  <script>
    const tokenKey = 'rpbackend.session';
    const apiBase = '';

    function getToken() { return localStorage.getItem(tokenKey) || ''; }
    function setToken(token) {
      if (token) localStorage.setItem(tokenKey, token);
      else localStorage.removeItem(tokenKey);
      syncTokenView();
    }
    function syncTokenView() {
      document.querySelectorAll('[data-token-view]').forEach((node) => {
        node.textContent = getToken() || '未登录';
      });
      const auth = document.getElementById('auth-status');
      if (auth) {
        auth.className = 'status ' + (getToken() ? 'ok' : '');
        auth.innerHTML = '<span class="status-dot"></span><span>' + (getToken() ? '已保存会话令牌' : '尚未登录') + '</span>';
      }
    }
    async function api(path, options = {}) {
      const headers = Object.assign({'Content-Type': 'application/json'}, options.headers || {});
      const token = getToken();
      if (token) headers['X-Session-Token'] = token;
      const res = await fetch(apiBase + path, Object.assign({}, options, {headers}));
      const text = await res.text();
      let data = null;
      try { data = text ? JSON.parse(text) : null; } catch { data = text; }
      if (!res.ok) {
        const msg = data && data.error ? data.error : ('HTTP ' + res.status);
        throw new Error(msg);
      }
      return data;
    }
    function pretty(value) { return JSON.stringify(value, null, 2); }
    function setOutput(id, value) {
      const node = document.getElementById(id);
      if (node) node.textContent = typeof value === 'string' ? value : pretty(value);
    }
    async function registerAccount() {
      const payload = {
        username: document.getElementById('reg-username').value,
        password: document.getElementById('reg-password').value,
        display_name: document.getElementById('reg-display').value,
        role: document.getElementById('reg-role') ? document.getElementById('reg-role').value : 'user'
      };
      const data = await api('/api/auth/register', {method: 'POST', body: pretty(payload)});
      setToken(data.token);
      setOutput('auth-result', data);
      await whoami();
    }
    async function loginAccount() {
      const payload = {
        username: document.getElementById('login-username').value,
        password: document.getElementById('login-password').value,
      };
      const data = await api('/api/auth/login', {method: 'POST', body: pretty(payload)});
      setToken(data.token);
      setOutput('auth-result', data);
      await whoami();
    }
    async function logoutAccount() {
      try { await api('/api/auth/logout', {method: 'POST', body: '{}'}); } catch (e) {}
      setToken('');
      setOutput('auth-result', {ok: true});
      syncTokenView();
    }
    async function whoami() {
      try {
        const data = await api('/api/auth/whoami');
        setOutput('whoami-result', data);
        return data;
      } catch (err) {
        setOutput('whoami-result', {error: err.message});
        throw err;
      }
    }
    async function loadRooms() {
      const data = await api('/api/user/rooms');
      setOutput('rooms-result', data);
    }
    async function createRoom() {
      const payload = {
        name: document.getElementById('room-name').value,
        setting: document.getElementById('room-setting').value,
        summary: document.getElementById('room-summary').value,
        max_characters: 12,
      };
      const data = await api('/api/user/rooms', {method: 'POST', body: pretty(payload)});
      setOutput('room-create-result', data);
      await loadRooms();
    }
    async function loadUsers() {
      const key = document.getElementById('admin-key').value.trim();
      const headers = key ? {'X-API-Key': key} : {};
      const res = await fetch('/api/admin/users', {headers});
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
      setOutput('users-result', data);
    }
    async function seedDemo() {
      const key = document.getElementById('admin-key').value.trim();
      const headers = {'Content-Type': 'application/json'};
      if (key) headers['X-API-Key'] = key;
      const res = await fetch('/api/admin/demo/seed', {method: 'POST', headers, body: '{}'});
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
      setOutput('seed-result', data);
    }
    window.addEventListener('DOMContentLoaded', async () => {
      syncTokenView();
      const autoWho = document.getElementById('auto-whoami');
      if (autoWho) {
        try { await whoami(); } catch (e) {}
      }
      const autoRooms = document.getElementById('auto-load-rooms');
      if (autoRooms) {
        try { await loadRooms(); } catch (e) {}
      }
      const autoUsers = document.getElementById('auto-load-users');
      if (autoUsers) {
        try { await loadUsers(); } catch (e) {}
      }
    });
  </script>
</body>
</html>`
	return strings.NewReplacer(
		"{{TITLE}}", html.EscapeString(title),
		"{{BODY}}", body,
	).Replace(template)
}

func landingPanel() string {
	return `
<div class="hero">
  <section class="panel">
    <p class="status ok"><span class="status-dot"></span><span>Go RP Backend · Frontend Skeleton</span></p>
    <h1 class="title">房间制 RP 后端控制台</h1>
    <p class="subtitle">这是一个可以直接运行的最小前端骨架：支持注册、登录、whoami、用户房间与管理员面板。你后面可以很容易把这里替换成 Vue/TS 前端。</p>
    <div class="chips">
      <span class="chip">Session Token</span>
      <span class="chip">Admin API Key</span>
      <span class="chip">Room Dashboard</span>
      <span class="chip">User/Admin Split</span>
    </div>
    <div class="row" style="margin-top:18px;">
      <a class="btn" href="/user">打开用户面板</a>
      <a class="btn secondary" href="/admin">打开管理面板</a>
    </div>
  </section>
  <section class="panel">
    <h2 style="margin-top:0;">当前会话</h2>
    <div id="auth-status" class="status"><span class="status-dot"></span><span>尚未登录</span></div>
    <p class="muted">令牌缓存：<code data-token-view>未登录</code></p>
    <div class="row">
      <button class="btn secondary" onclick="whoami().catch(()=>{})" id="auto-whoami">刷新身份</button>
      <button class="btn danger" onclick="logoutAccount()">退出登录</button>
    </div>
    <pre id="whoami-result">点击刷新身份查看当前账户</pre>
  </section>
</div>
<div class="grid">
  <section class="panel col-7">
    <h2 style="margin-top:0;">注册 / 登录</h2>
    <div class="grid">
      <div class="col-12 card">
        <h3>注册</h3>
        <div class="field"><label>用户名</label><input id="reg-username" placeholder="alice" /></div>
        <div class="field"><label>密码</label><input id="reg-password" type="password" placeholder="••••••••" /></div>
        <div class="field"><label>显示名</label><input id="reg-display" placeholder="Alice" /></div>
        <div class="field"><label>角色</label><select id="reg-role"><option value="user">user</option><option value="admin">admin</option></select></div>
        <div class="row"><button class="btn" onclick="registerAccount()">注册并登录</button></div>
      </div>
      <div class="col-12 card">
        <h3>登录</h3>
        <div class="field"><label>用户名</label><input id="login-username" placeholder="alice" /></div>
        <div class="field"><label>密码</label><input id="login-password" type="password" placeholder="••••••••" /></div>
        <div class="row"><button class="btn" onclick="loginAccount()">登录</button></div>
      </div>
    </div>
    <h3>认证结果</h3>
    <pre id="auth-result">尚未操作</pre>
  </section>
  <section class="panel col-5">
    <h2 style="margin-top:0;">快捷入口</h2>
    <div class="list">
      <div class="item"><strong><a href="/user">用户面板</a></strong><br/><small>查看房间列表、创建房间、后续可以扩展消息与 RAG。</small></div>
      <div class="item"><strong><a href="/admin">管理面板</a></strong><br/><small>查看管理员账户列表、初始化示例房间。</small></div>
      <div class="item"><strong>提示</strong><br/><small>如果你设置了 <code>AUTH_SECRET</code>，会话 token 会用该密钥对应的账号体系进行管理。</small></div>
    </div>
  </section>
</div>`
}

func userPanel() string {
	return `
<div class="hero">
  <section class="panel">
    <h1 class="title">用户面板</h1>
    <p class="subtitle">这里是普通用户工作区：登录后可以创建房间、查看房间、后续扩展消息和角色管理。</p>
    <div class="row" style="margin-top:16px;">
      <a class="btn secondary" href="/">返回首页</a>
      <button class="btn secondary" onclick="whoami().catch(()=>{})" id="auto-whoami">刷新身份</button>
      <button class="btn danger" onclick="logoutAccount()">退出登录</button>
    </div>
  </section>
  <section class="panel">
    <h2 style="margin-top:0;">当前身份</h2>
    <div id="auth-status" class="status"><span class="status-dot"></span><span>尚未登录</span></div>
    <p class="muted">令牌缓存：<code data-token-view>未登录</code></p>
    <pre id="whoami-result">点击刷新身份查看当前账户</pre>
  </section>
</div>
<div class="grid">
  <section class="panel col-7">
    <h2 style="margin-top:0;">创建房间</h2>
    <div class="field"><label>房间名</label><input id="room-name" placeholder="清晨的图书馆" /></div>
    <div class="field"><label>场景</label><input id="room-setting" placeholder="现代都市 / 学院 / 奇幻" /></div>
    <div class="field"><label>摘要</label><textarea id="room-summary" placeholder="描述这个房间的背景、规则和氛围"></textarea></div>
    <div class="row">
      <button class="btn" onclick="createRoom()">创建</button>
      <button class="btn secondary" onclick="loadRooms().catch(console.error)" id="auto-load-rooms">刷新列表</button>
    </div>
    <h3>创建结果</h3>
    <pre id="room-create-result">尚未创建</pre>
  </section>
  <section class="panel col-5">
    <h2 style="margin-top:0;">房间列表</h2>
    <pre id="rooms-result">点击刷新列表</pre>
  </section>
</div>`
}

func adminPanel() string {
	return `
<div class="hero">
  <section class="panel">
    <h1 class="title">管理员面板</h1>
    <p class="subtitle">这里是管理端工作区：需要 ` + "`ADMIN_API_KEY`" + ` 才能访问管理员接口，适合后续扩展更细的权限页。</p>
    <div class="row" style="margin-top:16px;">
      <a class="btn secondary" href="/">返回首页</a>
      <button class="btn secondary" onclick="loadUsers().catch(console.error)" id="auto-load-users">刷新账户</button>
      <button class="btn" onclick="seedDemo().catch(console.error)">初始化示例房间</button>
    </div>
  </section>
  <section class="panel">
    <h2 style="margin-top:0;">管理员密钥</h2>
    <div class="field"><label>ADMIN_API_KEY</label><input id="admin-key" placeholder="输入管理员密钥" /></div>
    <p class="muted">这个输入只在浏览器本地使用，不会自动保存。</p>
    <pre id="seed-result">尚未操作</pre>
  </section>
</div>
<div class="grid">
  <section class="panel col-6">
    <h2 style="margin-top:0;">管理员账户列表</h2>
    <pre id="users-result">点击刷新账户</pre>
  </section>
  <section class="panel col-6">
    <h2 style="margin-top:0;">后续扩展位</h2>
    <div class="list">
      <div class="item"><strong>多级页面</strong><br/><small>可以在这里继续拆出 <code>/admin/rooms</code>、<code>/admin/users</code>、<code>/admin/settings</code>。</small></div>
      <div class="item"><strong>RBAC</strong><br/><small>当前已具备 session + admin key 双入口，后面可继续细化权限粒度。</small></div>
      <div class="item"><strong>数据接入</strong><br/><small>Mongo 启用后这里就能直接展示真实后端数据。</small></div>
    </div>
  </section>
</div>`
}
