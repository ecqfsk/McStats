(() => {
  "use strict";

  const API = "/api/v1";
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => [...el.querySelectorAll(s)];

  const state = {
    servers: [],
    statuses: {},
    selectedId: null,
    history: [],
    stats: null,
  };

  function toast(msg, err = false) {
    const el = document.createElement("div");
    el.className = "toast" + (err ? " err" : "");
    el.textContent = msg;
    document.body.appendChild(el);
    setTimeout(() => el.remove(), 2800);
  }

  async function api(path, opts = {}) {
    const res = await fetch(API + path, {
      headers: {
        Accept: "application/json",
        ...(opts.body ? { "Content-Type": "application/json" } : {}),
      },
      ...opts,
    });
    if (res.status === 204) return null;
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || data.details || `HTTP ${res.status}`);
    return data;
  }

  function esc(s) {
    return String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function n(v) {
    if (v == null || Number.isNaN(v)) return "—";
    return Number(v).toLocaleString("pt-BR");
  }

  function tag(st) {
    if (!st) return `<span class="tag">…</span>`;
    return st.online
      ? `<span class="tag on">online</span>`
      : `<span class="tag off">offline</span>`;
  }

  function kv(st, extras = {}) {
    if (!st) return `<p class="empty">sem dados</p>`;
    const items = [
      ["status", tag(st)],
      ["jogadores", st.online ? `${n(st.players_online)} / ${n(st.players_max)}` : "—"],
      ["latência", st.latency_ms != null ? `${st.latency_ms} ms` : "—"],
      ["versão", esc(st.version || "—")],
      ["protocolo", st.protocol || "—"],
    ];
    if (st.ip) items.push(["ip", esc(st.ip)]);
    if (extras.uptime != null) items.push(["uptime", `${Number(extras.uptime).toFixed(1)}%`]);
    if (extras.peak != null) items.push(["pico", n(extras.peak)]);
    if (extras.avg != null) items.push(["média", n(Math.round(extras.avg))]);

    return `
      <div class="kv">
        ${items
          .map(
            ([k, v]) =>
              `<div><span class="k">${k}</span><span class="v">${v}</span></div>`
          )
          .join("")}
      </div>
      ${st.error ? `<div class="error">${esc(st.error)}</div>` : ""}`;
  }

  function drawChart(canvas, history) {
    const ctx = canvas.getContext("2d");
    const dpr = window.devicePixelRatio || 1;
    const box = canvas.parentElement.getBoundingClientRect();
    const w = Math.max(box.width - 16, 80);
    const h = Math.max(box.height - 16, 60);
    canvas.width = w * dpr;
    canvas.height = h * dpr;
    canvas.style.width = w + "px";
    canvas.style.height = h + "px";
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    const empty = canvas.parentElement.querySelector(".chart-empty");
    if (!history || history.length < 2) {
      if (empty) empty.style.display = "grid";
      return;
    }
    if (empty) empty.style.display = "none";

    const pad = { t: 10, r: 8, b: 20, l: 34 };
    const pw = w - pad.l - pad.r;
    const ph = h - pad.t - pad.b;
    const vals = history.map((p) => (p.online ? p.players_online : 0));
    let maxY = Math.max(...vals, 1);
    maxY = Math.ceil(maxY * 1.1) || 1;

    ctx.strokeStyle = "#e5e7eb";
    ctx.fillStyle = "#9ca3af";
    ctx.font = "10px system-ui, sans-serif";
    ctx.lineWidth = 1;
    for (let i = 0; i <= 3; i++) {
      const y = pad.t + (ph * i) / 3;
      const val = Math.round(maxY * (1 - i / 3));
      ctx.beginPath();
      ctx.moveTo(pad.l, y);
      ctx.lineTo(w - pad.r, y);
      ctx.stroke();
      ctx.fillText(String(val), 2, y + 3);
    }

    const pts = history.map((_, i) => ({
      x: pad.l + (pw * i) / (history.length - 1),
      y: pad.t + ph * (1 - vals[i] / maxY),
    }));

    // soft fill
    ctx.beginPath();
    ctx.moveTo(pts[0].x, pad.t + ph);
    pts.forEach((p) => ctx.lineTo(p.x, p.y));
    ctx.lineTo(pts[pts.length - 1].x, pad.t + ph);
    ctx.closePath();
    const g = ctx.createLinearGradient(0, pad.t, 0, pad.t + ph);
    g.addColorStop(0, "rgba(22,163,74,0.18)");
    g.addColorStop(1, "rgba(22,163,74,0)");
    ctx.fillStyle = g;
    ctx.fill();

    ctx.beginPath();
    pts.forEach((p, i) => (i ? ctx.lineTo(p.x, p.y) : ctx.moveTo(p.x, p.y)));
    ctx.strokeStyle = "#16a34a";
    ctx.lineWidth = 2;
    ctx.lineJoin = "round";
    ctx.stroke();

    const last = pts[pts.length - 1];
    ctx.beginPath();
    ctx.arc(last.x, last.y, 3, 0, Math.PI * 2);
    ctx.fillStyle = "#16a34a";
    ctx.fill();

    const fmt = (iso) => {
      try {
        return new Date(iso).toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" });
      } catch {
        return "";
      }
    };
    ctx.fillStyle = "#9ca3af";
    ctx.fillText(fmt(history[0].timestamp), pad.l, h - 4);
    const end = fmt(history[history.length - 1].timestamp);
    ctx.fillText(end, w - pad.r - ctx.measureText(end).width, h - 4);
  }

  function renderList() {
    const root = $("#servers-list");
    if (!state.servers.length) {
      root.innerHTML = `<p class="empty">Nenhum servidor ainda.<br>Adicione um ou faça um ping.</p>`;
      return;
    }
    root.innerHTML = state.servers
      .map((s) => {
        const st = state.statuses[s.id];
        const players = st?.online
          ? `${n(st.players_online)}/${n(st.players_max)}`
          : st
            ? "offline"
            : "…";
        return `
          <button type="button" class="item ${state.selectedId === s.id ? "active" : ""}" data-id="${esc(s.id)}">
            <div class="meta">
              <div class="name">${esc(s.name)}</div>
              <div class="addr">${esc(s.address)}</div>
            </div>
            <div class="side">
              <div>${st ? (st.online ? '<span class="tag on">on</span>' : '<span class="tag off">off</span>') : "…"}</div>
              <div style="margin-top:4px">${players}</div>
            </div>
          </button>`;
      })
      .join("");

    $$(".item", root).forEach((btn) => {
      btn.addEventListener("click", () => selectServer(btn.dataset.id));
    });
  }

  function renderDetail() {
    const panel = $("#detail-panel");
    if (!state.selectedId) {
      panel.innerHTML = `<p class="empty">Selecione um servidor para ver os detalhes.</p>`;
      return;
    }
    const srv = state.servers.find((s) => s.id === state.selectedId);
    const st = state.statuses[state.selectedId];
    const stats = state.stats;

    const sample =
      st?.players_sample?.length > 0
        ? `<div class="chart-label">Sample</div>
           <div class="sample">${st.players_sample.map((p) => esc(p.name)).join(" · ")}</div>`
        : "";

    panel.innerHTML = `
      <div class="detail-top">
        <div>
          <h3>${esc(srv?.name || "—")}</h3>
          <div class="addr">${esc(srv?.address || "")}</div>
        </div>
        <div class="detail-actions">
          <button type="button" class="btn btn-sm btn-ghost" id="btn-detail-refresh">Atualizar</button>
          <button type="button" class="btn btn-sm btn-danger" id="btn-detail-delete">Remover</button>
        </div>
      </div>
      <div class="status-head">
        ${st?.favicon ? `<img class="favicon" src="${esc(st.favicon)}" alt="" width="48" height="48" />` : ""}
        <div style="flex:1">
          <div style="margin-bottom:6px">${tag(st)}</div>
          ${st?.motd ? `<p class="motd">${esc(st.motd)}</p>` : ""}
        </div>
      </div>
      ${kv(st, {
        uptime: stats?.uptime_percent,
        peak: stats?.peak_players,
        avg: stats?.avg_players_when_online,
      })}
      <div class="chart-label">Jogadores · 24h</div>
      <div class="chart-box">
        <canvas id="history-chart"></canvas>
        <div class="chart-empty">sem histórico ainda</div>
      </div>
      ${sample}`;

    $("#btn-detail-refresh")?.addEventListener("click", () => loadServerDetail(state.selectedId, true));
    $("#btn-detail-delete")?.addEventListener("click", () => deleteServer(state.selectedId));

    requestAnimationFrame(() => {
      const c = $("#history-chart");
      if (c) drawChart(c, state.history);
    });
  }

  function renderLookup(st) {
    const box = $("#lookup-result");
    if (!st) {
      box.classList.add("hidden");
      box.innerHTML = "";
      return;
    }
    box.classList.remove("hidden");
    box.innerHTML = `
      <div class="status-head">
        ${st.favicon ? `<img class="favicon" src="${esc(st.favicon)}" alt="" width="48" height="48" />` : ""}
        <div>
          <h3>${esc(st.address)}</h3>
          ${tag(st)}
        </div>
      </div>
      ${st.motd ? `<p class="motd">${esc(st.motd)}</p>` : ""}
      ${kv(st)}
      <p style="margin:14px 0 0">
        <button type="button" class="btn btn-sm btn-primary" id="btn-track-lookup">Rastrear este servidor</button>
      </p>`;

    $("#btn-track-lookup")?.addEventListener("click", async () => {
      try {
        await api("/servers", {
          method: "POST",
          body: JSON.stringify({ name: st.host, address: st.address }),
        });
        toast("Servidor adicionado");
        await loadServers(true);
      } catch (e) {
        toast(e.message, true);
      }
    });
  }

  async function loadHealth() {
    const el = $("#api-status");
    try {
      const h = await fetch("/health").then((r) => r.json());
      el.textContent = `API ok · ${h.uptime}`;
      el.className = "badge ok";
      $("#api-version").textContent = h.version || "1.0.0";
    } catch {
      el.textContent = "API offline";
      el.className = "badge bad";
    }
  }

  async function loadServers(withStatus = true) {
    try {
      const data = await api("/servers");
      state.servers = data.servers || [];
      renderList();
      if (withStatus && state.servers.length) {
        await Promise.all(
          state.servers.map(async (s) => {
            try {
              state.statuses[s.id] = await api(`/servers/${s.id}/status?favicon=true`);
            } catch {
              state.statuses[s.id] = { online: false, error: "falha" };
            }
          })
        );
        renderList();
        if (state.selectedId) renderDetail();
      }
    } catch (e) {
      $("#servers-list").innerHTML = `<p class="empty">${esc(e.message)}</p>`;
    }
  }

  async function selectServer(id) {
    state.selectedId = id;
    renderList();
    await loadServerDetail(id, false);
  }

  async function loadServerDetail(id, force) {
    try {
      const q = force ? "?force=true&favicon=true" : "?favicon=true";
      const [st, hist, stats] = await Promise.all([
        api(`/servers/${id}/status${q}`),
        api(`/servers/${id}/history?hours=24&limit=500`),
        api(`/servers/${id}/stats?hours=24&current=false`),
      ]);
      state.statuses[id] = st;
      state.history = hist.history || [];
      state.stats = stats;
      renderList();
      renderDetail();
    } catch (e) {
      toast(e.message, true);
    }
  }

  async function deleteServer(id) {
    if (!confirm("Remover este servidor e o histórico?")) return;
    try {
      await api(`/servers/${id}`, { method: "DELETE" });
      delete state.statuses[id];
      if (state.selectedId === id) {
        state.selectedId = null;
        state.history = [];
        state.stats = null;
      }
      toast("Removido");
      await loadServers(false);
      renderDetail();
    } catch (e) {
      toast(e.message, true);
    }
  }

  $("#lookup-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const address = $("#lookup-address").value.trim();
    if (!address) return;
    const btn = e.target.querySelector("button");
    btn.disabled = true;
    try {
      renderLookup(await api(`/status?address=${encodeURIComponent(address)}&force=true`));
    } catch (err) {
      toast(err.message, true);
      renderLookup(null);
    } finally {
      btn.disabled = false;
    }
  });

  $("#btn-refresh-all").addEventListener("click", async () => {
    const btn = $("#btn-refresh-all");
    btn.disabled = true;
    await loadHealth();
    await loadServers(true);
    if (state.selectedId) await loadServerDetail(state.selectedId, true);
    btn.disabled = false;
    toast("Atualizado");
  });

  const modal = $("#add-modal");
  $("#btn-add-open").addEventListener("click", () => {
    $("#add-name").value = "";
    $("#add-address").value = "";
    modal.showModal();
  });
  $("#btn-add-cancel").addEventListener("click", () => modal.close());
  $("#add-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = $("#add-name").value.trim();
    const address = $("#add-address").value.trim();
    if (!address) return;
    try {
      const srv = await api("/servers", {
        method: "POST",
        body: JSON.stringify({ name, address }),
      });
      modal.close();
      toast("Servidor adicionado");
      await loadServers(true);
      selectServer(srv.id);
    } catch (err) {
      toast(err.message, true);
    }
  });

  window.addEventListener("resize", () => {
    const c = $("#history-chart");
    if (c && state.history.length) drawChart(c, state.history);
  });

  (async () => {
    await loadHealth();
    await loadServers(true);
    if (state.servers.length) selectServer(state.servers[0].id);
    setInterval(async () => {
      await loadHealth();
      await loadServers(true);
      if (state.selectedId) {
        try {
          state.history =
            (await api(`/servers/${state.selectedId}/history?hours=24&limit=500`)).history || [];
          state.stats = await api(`/servers/${state.selectedId}/stats?hours=24&current=false`);
          renderDetail();
        } catch {
          /* ignore */
        }
      }
    }, 45000);
  })();
})();
