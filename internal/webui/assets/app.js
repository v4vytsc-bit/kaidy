(() => {
  const state = {
    view: "home",
    prevView: "home",
    settings: {},
    tracker: null,
    trackerBusy: false,
    trackerShowMalCreds: false,
    trackerShowMalCallback: false,
    pendingSyncConfirm: null,
    themes: [],
    privateMode: false,
    searchMode: "anilist",
    spotlight: [],
    spotlightIdx: 0,
    spotlightTimer: null,
    trending: [],
    continueWatching: [],
    searchItems: null,
    searchQuery: "",
    library: { Watching: [], Planning: [], Completed: [], Paused: [], Dropped: [], Rewatching: [] },
    libCat: "Watching",
    watch: {
      anime: null,
      subEps: [],
      dubEps: [],
      audio: "sub",
      episode: 1,
      rangeIdx: 0,
      streams: [],
      streamIdx: 0,
      skipTimes: {},
      markedCurrent: false,
      hls: null,
    },
    dlTimer: null,
  };

  const $ = (sel) => document.querySelector(sel);
  const esc = (s) => String(s || "").replace(/[&<>"']/g, (m) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[m]));
  const cleanSynopsis = (s) => String(s || "").replace(/<br\s*\/?>/gi, " ").replace(/<[^>]+>/g, "").replace(/\s+/g, " ").trim();
  const animeTitle = (a) => (a && (a.Title || a.EnglishTitle || a.RomajiTitle)) || "Unknown Anime";

  let toastTimer = null;
  function showToast(msg) {
    const el = $("#toast");
    el.textContent = msg;
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.hidden = true; }, 3200);
  }

  async function api(path, opts = {}) {
    const res = await fetch(path, opts);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    return data;
  }

  function applyTheme(name) {
    const t = state.themes.find((x) => x.name === name) || state.themes[0];
    if (!t) return;
    const mode = t.mode === "light" ? "light" : "dark";
    document.documentElement.dataset.mode = mode;
    const r = document.documentElement.style;
    r.setProperty("--bg", t.bg);
    r.setProperty("--surface", t.surface);
    r.setProperty("--surface-2", t.surface2);
    r.setProperty("--border", t.border);
    r.setProperty("--text", t.text);
    r.setProperty("--muted", t.muted);
    r.setProperty("--accent", t.accent);
    r.setProperty("--accent-2", t.accent2);
    r.setProperty("--accent-fg", t.accentFg);
    r.setProperty("--badge-new", t.badgeNew);
    r.setProperty("--badge-sub", t.badgeSub);
    r.setProperty("--badge-dub", t.badgeDub);
    r.setProperty("--success", t.success);
    r.setProperty("--warning", t.warning);
    r.setProperty("--error", t.error);
    r.setProperty("--shadow", mode === "light" ? "rgba(15, 23, 42, 0.10)" : "rgba(0, 0, 0, 0.42)");
    const metaTheme = $("#meta-theme-color");
    if (metaTheme) metaTheme.setAttribute("content", t.bg);
    $("#quick-theme-name").textContent = t.name;
    document.querySelectorAll(".swatch").forEach((s) => s.classList.toggle("selected", s.dataset.theme === t.name));
  }

  function switchView(next) {
    if (state.view !== next && next === "watch") state.prevView = state.view;
    if (state.view === "watch" && next !== "watch") {
      stopPlayer();
    }
    state.view = next;
    document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === `view-${next}`));
    document.querySelectorAll(".nav-pill, .dock-btn").forEach((b) => b.classList.toggle("active", b.dataset.view === next));
    if (next === "library") loadLibrary();
    if (next === "downloads") startDownloadPolling();
    else stopDownloadPolling();
    if (next === "settings") renderSettings();
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  function renderSpotlight() {
    const wrap = $("#spotlight-wrap");
    if (!state.spotlight.length) {
      wrap.innerHTML = `<div class="spotlight-skeleton">No trending spotlight titles available right now. Use Search above!</div>`;
      return;
    }
    const idx = ((state.spotlightIdx % state.spotlight.length) + state.spotlight.length) % state.spotlight.length;
    const a = state.spotlight[idx];
    const title = animeTitle(a);
    const cover = a.CoverURL || "./kaidy.png";
    const meta = [];
    if (a.Format) meta.push(`<span class="meta-pill">${esc(a.Format)}</span>`);
    if (a.CommunityScore > 0) meta.push(`<span class="meta-pill score">★ ${a.CommunityScore.toFixed(1)}</span>`);
    if (a.TotalEpisodes > 0) meta.push(`<span class="meta-pill sub">SUB ${a.TotalEpisodes}</span>`);
    if (a.Year > 0) meta.push(`<span class="meta-pill">${a.Year}</span>`);
    if (Array.isArray(a.Genres)) {
      a.Genres.slice(0, 3).forEach((g) => meta.push(`<span class="meta-pill">${esc(g)}</span>`));
    }
    const dots = state.spotlight.map((_, i) => `<button class="spot-dot ${i === idx ? "active" : ""}" data-spot="${i}" type="button" aria-label="Slide ${i + 1}"></button>`).join("");

    wrap.innerHTML = `
      <div class="spot-bg" style="background-image:url('${esc(cover)}')"></div>
      <div class="spot-scrim"></div>
      <div class="spot-content">
        <img class="spot-poster" src="${esc(cover)}" alt="${esc(title)}" />
        <div>
          <span class="spot-rank">#${idx + 1} Spotlight</span>
          <h1 class="spot-title">${esc(title)}</h1>
          <div class="spot-meta">${meta.join("")}</div>
          <p class="spot-syn">${esc(cleanSynopsis(a.Description) || "Stream in-page or via MPV with AniSkip, Discord RPC, and AniList/MAL sync.")}</p>
          <div class="spot-actions">
            <button class="cta-btn" id="spot-watch-btn" type="button">▶ Watch Now</button>
            <button class="cta-btn secondary" id="spot-mpv-btn" type="button">Open in MPV</button>
          </div>
        </div>
      </div>
      <div class="spot-nav">
        <div class="spot-dots">${dots}</div>
        <button class="spot-arrow" id="spot-prev" type="button" aria-label="Previous">‹</button>
        <button class="spot-arrow" id="spot-next" type="button" aria-label="Next">›</button>
      </div>
    `;

    $("#spot-watch-btn").onclick = () => openWatch(a);
    $("#spot-mpv-btn").onclick = () => launchExternal(a, Math.max(1, (a.Progress || 0) + 1), state.watch.audio);
    $("#spot-prev").onclick = () => { state.spotlightIdx--; renderSpotlight(); resetSpotlightTimer(); };
    $("#spot-next").onclick = () => { state.spotlightIdx++; renderSpotlight(); resetSpotlightTimer(); };
    wrap.querySelectorAll(".spot-dot").forEach((d) => {
      d.onclick = () => { state.spotlightIdx = Number(d.dataset.spot); renderSpotlight(); resetSpotlightTimer(); };
    });
  }

  function resetSpotlightTimer() {
    clearInterval(state.spotlightTimer);
    if (state.spotlight.length > 1) {
      state.spotlightTimer = setInterval(() => {
        if (state.view === "home") {
          state.spotlightIdx = (state.spotlightIdx + 1) % state.spotlight.length;
          renderSpotlight();
        }
      }, 4000);
    }
  }

  function makeAnimeCard(a, { showProgress = false, showPlus = false } = {}) {
    const card = document.createElement("article");
    card.className = "anime-card";
    const title = animeTitle(a);
    const cover = a.CoverURL || "./kaidy.png";
    const score = a.CommunityScore > 0 ? a.CommunityScore : a.Score;
    const pct = a.TotalEpisodes > 0 ? Math.min(100, Math.round(((a.Progress || 0) / a.TotalEpisodes) * 100)) : 0;

    card.innerHTML = `
      <div class="card-poster-wrap">
        <img class="card-poster" src="${esc(cover)}" alt="${esc(title)}" loading="lazy" />
        <div class="card-play-overlay"><div class="card-play-circle">▶</div></div>
        <div class="card-badges-top">
          ${a.HasNewEpisodes ? `<span class="c-badge new">NEW</span>` : `<span></span>`}
          ${score > 0 ? `<span class="c-badge score">★ ${score.toFixed(1)}</span>` : ``}
        </div>
        <div class="card-badges-bot">
          ${a.TotalEpisodes > 0 ? `<span class="c-badge sub">EP ${a.TotalEpisodes}</span>` : `<span class="c-badge sub">SUB</span>`}
          ${a.Format ? `<span class="c-badge">${esc(a.Format)}</span>` : ``}
        </div>
      </div>
      <div class="card-body">
        <div class="card-title">${esc(title)}</div>
        <div class="card-meta">
          <span>${showProgress || a.Progress > 0 ? `Ep ${a.Progress || 0}/${a.TotalEpisodes || "?"}` : (a.Year || a.Status || "Anime")}</span>
          ${showPlus ? `<button class="card-plus-btn" type="button" title="Increment progress">+1</button>` : ``}
        </div>
        ${showProgress || a.Progress > 0 ? `<div class="prog-track"><div class="prog-fill" style="width:${pct}%"></div></div>` : ``}
      </div>
    `;
    card.onclick = (e) => {
      if (e.target.closest(".card-plus-btn")) return;
      openWatch(a);
    };
    const plusBtn = card.querySelector(".card-plus-btn");
    if (plusBtn) {
      plusBtn.onclick = async (e) => {
        e.stopPropagation();
        const nextEp = a.TotalEpisodes > 0 ? Math.min(a.TotalEpisodes, (a.Progress || 0) + 1) : (a.Progress || 0) + 1;
        try {
          await api("/api/progress", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ anime: a, progress: nextEp }) });
          a.Progress = nextEp;
          showToast(`Updated ${title} → Ep ${nextEp}`);
          renderLibraryGrid();
        } catch (err) {
          showToast(err.message);
        }
      };
    }
    return card;
  }

  function renderHome() {
    renderSpotlight();
    const contSec = $("#continue-section");
    const contRow = $("#continue-row");
    if (state.continueWatching.length) {
      contSec.hidden = false;
      contRow.innerHTML = "";
      state.continueWatching.forEach((a) => contRow.appendChild(makeAnimeCard(a, { showProgress: true })));
    } else {
      contSec.hidden = true;
    }

    const items = state.searchItems !== null ? state.searchItems : state.trending;
    $("#main-grid-title").textContent = state.searchItems !== null ? `Search: "${state.searchQuery}" (${items.length})` : "Trending Now";
    $("#clear-search-btn").hidden = state.searchItems === null;

    const grid = $("#home-grid");
    grid.innerHTML = "";
    if (!items.length) {
      grid.innerHTML = `<p class="muted">No anime found.</p>`;
    } else {
      items.forEach((a) => grid.appendChild(makeAnimeCard(a)));
    }
  }

  async function openWatch(animeItem) {
    state.watch.anime = { ...animeItem };
    state.watch.subEps = [];
    state.watch.dubEps = [];
    state.watch.streams = [];
    state.watch.skipTimes = {};
    state.watch.markedCurrent = false;
    state.watch.rangeIdx = 0;
    state.watch.audio = (state.settings.SubOrDub || "sub").toLowerCase() === "dub" ? "dub" : "sub";
    switchView("watch");

    const targetEp = Math.max(1, (animeItem.Progress || 0) + 1);
    state.watch.episode = targetEp;
    $("#watch-crumb-title").textContent = animeTitle(animeItem);
    $("#watch-provider-pill").textContent = animeItem.ProviderName || "Auto Stack";
    $("#ep-grid").innerHTML = `<p class="muted small">Loading episodes...</p>`;
    showPlayerOverlay(`Loading Episode ${targetEp}...`);
    renderWatchDetails(animeItem);

    const qs = new URLSearchParams({
      id: animeItem.ID || "",
      title: animeTitle(animeItem),
      englishTitle: animeItem.EnglishTitle || "",
      romajiTitle: animeItem.RomajiTitle || "",
      providerId: animeItem.ProviderID || "",
      providerName: animeItem.ProviderName || "",
      coverUrl: animeItem.CoverURL || "",
      anilistId: String(animeItem.AnilistID || 0),
      malId: String(animeItem.MalID || 0),
    });

    // Fire details+episodes AND first-episode stream resolution IN PARALLEL for instant video startup!
    const detailsPromise = api(`/api/anime/details?${qs}`);
    const streamPromise = loadEpisodeStream(targetEp, { quiet: true });

    try {
      const data = await detailsPromise;
      if (state.view !== "watch" || animeTitle(state.watch.anime) !== animeTitle(animeItem)) return;
      state.watch.anime = { ...animeItem, ...data.anime };
      state.watch.subEps = data.subEpisodes || [];
      state.watch.dubEps = data.dubEpisodes || [];
      if (state.watch.audio === "sub" && !state.watch.subEps.length && state.watch.dubEps.length) {
        state.watch.audio = "dub";
      } else if (state.watch.audio === "dub" && !state.watch.dubEps.length && state.watch.subEps.length) {
        state.watch.audio = "sub";
      }

      $("#watch-crumb-title").textContent = animeTitle(state.watch.anime);
      $("#watch-provider-pill").textContent = state.watch.anime.ProviderName || "Auto Stack";
      renderWatchDetails(state.watch.anime);
      renderRelated(state.watch.anime.Related || []);

      const activeEps = currentEpisodes();
      const found = activeEps.find((e) => e.Number >= targetEp) || activeEps[0];
      const resolvedEp = found ? found.Number : targetEp;
      renderAudioPills();
      renderEpisodePanel();

      await streamPromise;
      if (resolvedEp !== targetEp || !state.watch.streams.length) {
        await loadEpisodeStream(resolvedEp);
      }
    } catch (err) {
      showPlayerOverlay(`Failed to load episodes: ${err.message}`);
    }
  }

  function currentEpisodes() {
    return state.watch.audio === "dub" ? state.watch.dubEps : state.watch.subEps;
  }

  function renderAudioPills() {
    const wrap = $("#audio-pills");
    wrap.innerHTML = `
      <button class="pill ${state.watch.audio === "sub" ? "active" : ""}" data-audio="sub" type="button">SUB (${state.watch.subEps.length})</button>
      <button class="pill ${state.watch.audio === "dub" ? "active" : ""}" data-audio="dub" type="button">DUB (${state.watch.dubEps.length})</button>
    `;
    wrap.querySelectorAll(".pill").forEach((btn) => {
      btn.onclick = () => {
        state.watch.audio = btn.dataset.audio;
        renderAudioPills();
        renderEpisodePanel();
        loadEpisodeStream(state.watch.episode);
      };
    });
  }

  function renderEpisodePanel() {
    const eps = currentEpisodes();
    const sel = $("#ep-range-select");
    const chunk = 100;
    const ranges = Math.max(1, Math.ceil(eps.length / chunk));
    if (state.watch.rangeIdx >= ranges) state.watch.rangeIdx = 0;

    sel.innerHTML = "";
    for (let i = 0; i < ranges; i++) {
      const lo = i * chunk + 1;
      const hi = Math.min((i + 1) * chunk, eps.length || chunk);
      const opt = document.createElement("option");
      opt.value = String(i);
      opt.textContent = `EPS ${String(lo).padStart(3, "0")} - ${String(hi).padStart(3, "0")}`;
      if (i === state.watch.rangeIdx) opt.selected = true;
      sel.appendChild(opt);
    }

    const q = $("#ep-filter-input").value.trim().toLowerCase();
    const slice = q ? eps.filter((e) => String(e.Number).includes(q) || String(e.Label).toLowerCase().includes(q)) : eps.slice(state.watch.rangeIdx * chunk, (state.watch.rangeIdx + 1) * chunk);
    const grid = $("#ep-grid");
    grid.innerHTML = "";
    if (!slice.length) {
      grid.innerHTML = `<p class="muted small" style="grid-column:1/-1">No episodes listed for ${state.watch.audio.toUpperCase()}.</p>`;
      return;
    }
    const prog = state.watch.anime ? state.watch.anime.Progress || 0 : 0;
    slice.forEach((ep) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "ep-tile";
      if (ep.Number <= prog) btn.classList.add("watched");
      if (ep.Number === state.watch.episode) btn.classList.add("active");
      btn.textContent = ep.Label || String(ep.Number);
      btn.onclick = () => loadEpisodeStream(ep.Number);
      grid.appendChild(btn);
    });
  }

  function showPlayerOverlay(msg) {
    $("#player-status").textContent = msg;
    $("#player-overlay").hidden = false;
  }

  function hidePlayerOverlay() {
    $("#player-overlay").hidden = true;
  }

  function stopPlayer() {
    const video = $("#video-player");
    if (state.watch.hls) {
      state.watch.hls.destroy();
      state.watch.hls = null;
    }
    video.pause();
    video.removeAttribute("src");
    video.innerHTML = "";
    video.load();
    $("#skip-btn").hidden = true;
    fetch("/api/presence", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ active: false }) }).catch(() => {});
  }

  async function loadEpisodeStream(epNo, opts = {}) {
    state.watch.episode = epNo;
    state.watch.markedCurrent = false;
    state.watch.skipTimes = {};
    $("#skip-btn").hidden = true;
    if (!opts.quiet) renderEpisodePanel();
    showPlayerOverlay(`Resolving Episode ${epNo} (${state.watch.audio.toUpperCase()})...`);

    try {
      const [streamRes, skipRes] = await Promise.all([
        api("/api/stream/resolve", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            anime: state.watch.anime,
            episode: epNo,
            mode: state.watch.audio,
            quality: state.settings.StreamQuality || "best",
          }),
        }),
        api(`/api/aniskip?malId=${state.watch.anime.MalID || 0}&anilistId=${state.watch.anime.AnilistID || 0}&episode=${epNo}`).catch(() => ({})),
      ]);

      state.watch.streams = streamRes.streams || [];
      state.watch.streamIdx = streamRes.selectedIdx || 0;
      state.watch.skipTimes = skipRes || {};
      if (streamRes.providerName) $("#watch-provider-pill").textContent = streamRes.providerName;
      renderServerPills();
      if (!state.watch.streams.length) {
        showPlayerOverlay("No streams found. Try switching SUB/DUB or click Open in MPV.");
        return;
      }
      playSelectedStream(state.watch.streamIdx);
    } catch (err) {
      showPlayerOverlay(`Stream failed: ${err.message} — try another audio mode or Open in MPV.`);
    }
  }

  function renderServerPills() {
    const wrap = $("#server-pills");
    wrap.innerHTML = "";
    state.watch.streams.forEach((st, i) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `pill ${i === state.watch.streamIdx ? "active" : ""}`;
      btn.textContent = st.label;
      btn.onclick = () => playSelectedStream(i);
      wrap.appendChild(btn);
    });
  }

  function playSelectedStream(idx) {
    state.watch.streamIdx = idx;
    renderServerPills();
    const st = state.watch.streams[idx];
    if (!st) return;

    const video = $("#video-player");
    if (state.watch.hls) {
      state.watch.hls.destroy();
      state.watch.hls = null;
    }
    video.innerHTML = "";
    if (st.subtitleUrl) {
      const track = document.createElement("track");
      track.kind = "subtitles";
      track.label = "English";
      track.srclang = "en";
      track.src = st.subtitleUrl;
      track.default = true;
      video.appendChild(track);
    }

    if (st.isHls && window.Hls && window.Hls.isSupported()) {
      const hls = new window.Hls({ enableWorker: true });
      state.watch.hls = hls;
      hls.loadSource(st.streamUrl);
      hls.attachMedia(video);
      hls.on(window.Hls.Events.MANIFEST_PARSED, () => {
        hidePlayerOverlay();
        video.play().catch(() => {});
      });
      hls.on(window.Hls.Events.ERROR, (_, data) => {
        if (data.fatal) {
          showPlayerOverlay("Stream error — switch Server below or click Open in MPV.");
        }
      });
    } else {
      video.src = st.streamUrl;
      video.onloadedmetadata = () => {
        hidePlayerOverlay();
        video.play().catch(() => {});
      };
      video.onerror = () => showPlayerOverlay("Browser cannot decode this stream — click Open in MPV.");
    }

    const a = state.watch.anime;
    fetch("/api/presence", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        active: true,
        title: animeTitle(a),
        episode: state.watch.episode,
        total: a.TotalEpisodes || 0,
        coverUrl: a.CoverURL || "",
        anilistId: a.AnilistID || 0,
        malId: a.MalID || 0,
      }),
    }).catch(() => {});
  }

  function renderWatchDetails(a) {
    const card = $("#watch-details-card");
    const meta = [];
    if (a.CommunityScore > 0) meta.push(`<span class="meta-pill score">★ ${a.CommunityScore.toFixed(1)}</span>`);
    if (a.Format) meta.push(`<span class="meta-pill">${esc(a.Format)}</span>`);
    if (a.Status) meta.push(`<span class="meta-pill">${esc(a.Status)}</span>`);
    if (a.Year) meta.push(`<span class="meta-pill">${a.Year}</span>`);
    if (Array.isArray(a.Studios) && a.Studios.length) meta.push(`<span class="meta-pill">${esc(a.Studios[0])}</span>`);
    card.innerHTML = `
      <img class="det-poster" src="${esc(a.CoverURL || "./kaidy.png")}" alt="" />
      <div>
        <h2>${esc(animeTitle(a))}</h2>
        ${a.RomajiTitle && a.RomajiTitle !== animeTitle(a) ? `<p class="muted small">${esc(a.RomajiTitle)}</p>` : ""}
        <div class="spot-meta" style="margin-top:0.55rem">${meta.join("")}</div>
        <p class="det-syn">${esc(cleanSynopsis(a.Description) || "No synopsis available.")}</p>
      </div>
    `;
  }

  function renderRelated(rels) {
    const sec = $("#related-section");
    const row = $("#related-row");
    if (!rels.length) {
      sec.hidden = true;
      return;
    }
    sec.hidden = false;
    row.innerHTML = "";
    rels.forEach((r) => {
      const item = {
        Title: r.EnglishTitle || r.Title || r.RomajiTitle,
        EnglishTitle: r.EnglishTitle,
        RomajiTitle: r.RomajiTitle,
        AnilistID: r.AnilistID,
        MalID: r.MalID,
        TotalEpisodes: r.TotalEpisodes,
        Format: r.RelationType || r.Format,
        Year: r.Year,
        CommunityScore: r.Score,
        CoverURL: r.CoverURL,
      };
      row.appendChild(makeAnimeCard(item));
    });
  }

  async function launchExternal(anime, ep, mode) {
    try {
      const res = await api("/api/play/external", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ anime, episode: ep, mode }),
      });
      showToast(`Launching ${res.player || "mpv"} for Ep ${ep}...`);
    } catch (err) {
      showToast(`External player error: ${err.message}`);
    }
  }

  async function loadLibrary() {
    try {
      state.library = await api("/api/library");
      renderLibraryPills();
      renderLibraryGrid();
    } catch (err) {
      showToast(err.message);
    }
  }

  function renderLibraryPills() {
    const cats = ["Watching", "Planning", "Completed", "Paused", "Dropped", "Rewatching"];
    const wrap = $("#lib-cat-pills");
    wrap.innerHTML = cats.map((c) => {
      const cnt = (state.library[c] || []).length;
      return `<button class="pill ${state.libCat === c ? "active" : ""}" data-cat="${c}" type="button">${c} (${cnt})</button>`;
    }).join("");
    wrap.querySelectorAll(".pill").forEach((b) => {
      b.onclick = () => { state.libCat = b.dataset.cat; renderLibraryPills(); renderLibraryGrid(); };
    });
  }

  function renderLibraryGrid() {
    const q = $("#lib-filter-input").value.trim().toLowerCase();
    const raw = state.library[state.libCat] || [];
    const items = q ? raw.filter((a) => animeTitle(a).toLowerCase().includes(q) || (a.RomajiTitle || "").toLowerCase().includes(q)) : raw;
    const grid = $("#library-grid");
    grid.innerHTML = "";
    if (!items.length) {
      grid.innerHTML = `<p class="muted">No anime in ${state.libCat}.</p>`;
      return;
    }
    items.forEach((a) => grid.appendChild(makeAnimeCard(a, { showProgress: true, showPlus: true })));
  }

  async function refreshDownloads() {
    try {
      const data = await api("/api/downloads");
      $("#dl-dir-label").textContent = `Save folder: ${data.downloadDir || "$HOME/Videos/kaidy"}`;
      const list = $("#downloads-list");
      const jobs = data.jobs || [];
      if (!jobs.length) {
        list.innerHTML = `<div class="dl-card"><span class="muted">No active or queued downloads. Click ⬇ Download on any episode to queue one.</span></div>`;
        return;
      }
      list.innerHTML = jobs.map((j) => `
        <div class="dl-card">
          <div class="dl-top">
            <div>
              <strong>${esc(j.AnimeTitle)}</strong> · Ep ${esc(j.EpisodeLabel)} (${esc((j.Mode || "sub").toUpperCase())})
              <span class="meta-pill" style="margin-left:0.4rem">${esc(j.Status)}</span>
            </div>
            <div class="tb-group">
              <button class="tb-btn" data-dl-act="pause" data-id="${j.ID}" type="button">${j.Paused ? "Resume" : "Pause"}</button>
              <button class="tb-btn" data-dl-act="cancel" data-id="${j.ID}" type="button">Cancel</button>
            </div>
          </div>
          <div class="dl-bar"><div class="dl-bar-fill" style="width:${Math.min(100, Math.round(j.Percent || 0))}%"></div></div>
          <div class="muted small">${(j.Percent || 0).toFixed(1)}% ${j.SpeedBPS > 0 ? `· ${(j.SpeedBPS / 1048576).toFixed(1)} MB/s` : ""} ${j.Error ? `· ${esc(j.Error)}` : ""}</div>
        </div>
      `).join("");
      list.querySelectorAll("[data-dl-act]").forEach((btn) => {
        btn.onclick = async () => {
          await api("/api/downloads/action", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ action: btn.dataset.dlAct, id: Number(btn.dataset.id) }),
          });
          refreshDownloads();
        };
      });
    } catch {}
  }

  function startDownloadPolling() {
    refreshDownloads();
    stopDownloadPolling();
    state.dlTimer = setInterval(refreshDownloads, 1500);
  }
  function stopDownloadPolling() {
    clearInterval(state.dlTimer);
    state.dlTimer = null;
  }

  async function saveSettings(patch, toastLabel) {
    state.settings = { ...state.settings, ...patch };
    try {
      const res = await api("/api/settings", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(state.settings),
      });
      if (res.settings) state.settings = res.settings;
      showToast(res.notice || toastLabel || "Settings saved");
    } catch (err) {
      showToast(err.message);
    }
  }

  async function refreshAfterTrackerChange() {
    try {
      const [home, lib] = await Promise.all([api("/api/home"), api("/api/library")]);
      state.spotlight = home.spotlight || [];
      state.trending = home.trending || [];
      state.continueWatching = home.continueWatching || [];
      state.library = lib || state.library;
      if (state.view === "home" || !state.searchItems) renderHome();
      if (state.view === "library") {
        renderLibraryPills();
        renderLibraryGrid();
      }
      if (!state.privateMode && state.trending.length) {
        try {
          localStorage.setItem("kaidy-web-home-v1", JSON.stringify({
            spotlight: state.spotlight,
            trending: state.trending,
            continueWatching: state.continueWatching,
          }));
        } catch {}
      }
    } catch {}
  }

  async function trackerRequest(path, payload, fallbackMsg) {
    if (state.trackerBusy) return;
    state.trackerBusy = true;
    renderTrackerPanel();
    try {
      const res = await api(path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload || {}),
      });
      if (res.tracker) state.tracker = res.tracker;
      else if (res.result && res.result.status) state.tracker = res.result.status;
      state.pendingSyncConfirm = null;
      showToast(res.notice || (res.result && res.result.message) || fallbackMsg || "Tracker updated");
      await refreshAfterTrackerChange();
    } catch (err) {
      try {
        const st = await api("/api/tracker");
        if (st.tracker) state.tracker = st.tracker;
      } catch {}
      showToast(err.message || "Tracker action failed");
    } finally {
      state.trackerBusy = false;
      renderTrackerPanel();
    }
  }

  function renderTrackerPanel() {
    const panel = $("#tracker-panel");
    if (!panel) return;
    const t = state.tracker || {
      mode: "none",
      displayName: "Local only",
      privateMode: state.privateMode,
      privateTrackingRemote: state.settings.PrivateTrackingRemote || "none",
      aniListConnected: false,
      myAnimeListConnected: false,
      hasMalClientId: false,
      malClientId: "",
      hasMalClientSecret: false,
      canCrossSync: false,
      pendingMalAuth: false,
      needsAuth: false,
    };
    const busy = state.trackerBusy;
    const dis = busy ? "disabled" : "";

    let badgeClass = "muted";
    let badgeText = "Local Only";
    if (t.privateMode) {
      badgeClass = "warn";
      badgeText = "Private (-nh)";
    } else if (t.mode === "none") {
      badgeClass = "muted";
      badgeText = "Local Only";
    } else if (t.needsAuth) {
      badgeClass = "warn";
      badgeText = "Sign in required";
    } else {
      badgeClass = "ok";
      badgeText = `Connected · ${t.displayName}`;
    }

    const modes = [
      { key: "none", label: "Local Only" },
      { key: "anilist", label: "AniList" },
      { key: "myanimelist", label: "MyAnimeList" },
      { key: "anilist+myanimelist", label: "AniList + MAL" },
    ];

    const showCreds = state.trackerShowMalCreds || !t.hasMalClientId;
    const showCallback = state.trackerShowMalCallback || t.pendingMalAuth;
    const syncDisabled = busy || !t.canCrossSync ? "disabled" : "";

    let confirmHtml = "";
    if (state.pendingSyncConfirm) {
      const label = state.pendingSyncConfirm === "anilist_to_mal"
        ? "Replace MyAnimeList with AniList"
        : "Replace AniList with MyAnimeList";
      confirmHtml = `
        <div class="tracker-confirm">
          <span><strong>${esc(label)}?</strong> Overwrites the destination list after saving a local JSON backup.</span>
          <div class="tb-group">
            <button class="tb-btn accent" id="trk-confirm-yes" type="button" ${dis}>Confirm Replace</button>
            <button class="tb-btn" id="trk-confirm-no" type="button" ${dis}>Cancel</button>
          </div>
        </div>
      `;
    }

    panel.innerHTML = `
      <div class="tracker-head">
        <div>
          <h2>Tracker Account &amp; Sync</h2>
          <p class="muted small">Switch tracking mode, connect AniList or MyAnimeList, and sync lists without restarting Setup.</p>
        </div>
        <div class="tracker-head-actions">
          <span class="status-badge ${badgeClass}">${esc(badgeText)}</span>
          <button class="chip-btn" id="trk-refresh-btn" type="button" ${busy || t.needsAuth ? "disabled" : ""}>${busy ? "Working…" : "↻ Refresh List"}</button>
        </div>
      </div>

      <div class="tracker-section">
        <span class="tracker-label">Active Tracking Mode</span>
        <div class="tracker-mode-row">
          ${modes.map((m) => `<button class="pill ${t.mode === m.key ? "active" : ""}" data-trk-mode="${m.key}" type="button" ${dis}>${esc(m.label)}</button>`).join("")}
        </div>
      </div>

      <div class="tracker-accounts">
        <div class="tracker-acct-card">
          <div class="tracker-acct-head">
            <strong>AniList</strong>
            <span class="status-badge ${t.aniListConnected ? "ok" : "muted"}">${t.aniListConnected ? "Connected" : "Not connected"}</span>
          </div>
          <p class="tracker-hint">Uses your browser OAuth flow on localhost:8000 and saves an encrypted local token.</p>
          <div class="tracker-acct-actions">
            ${t.aniListConnected
              ? `<button class="tb-btn" id="trk-al-reconn" type="button" ${dis}>Reconnect</button>
                 <button class="tb-btn danger-outline" id="trk-al-disc" type="button" ${dis}>Disconnect</button>`
              : `<button class="tb-btn accent" id="trk-al-conn" type="button" ${dis}>Connect AniList</button>`}
          </div>
        </div>

        <div class="tracker-acct-card">
          <div class="tracker-acct-head">
            <strong>MyAnimeList</strong>
            <span class="status-badge ${t.myAnimeListConnected ? "ok" : (t.pendingMalAuth ? "warn" : "muted")}">${t.myAnimeListConnected ? "Connected" : (t.pendingMalAuth ? "Login pending" : "Not connected")}</span>
          </div>
          <p class="tracker-hint">${t.hasMalClientId ? `Client ID configured (${esc(t.malClientId.slice(0, 6))}…)${t.hasMalClientSecret ? " · Secret saved" : ""}.` : "Add your MyAnimeList API Client ID below to sign in."}</p>
          <div class="tracker-acct-actions">
            ${t.myAnimeListConnected
              ? `<button class="tb-btn" id="trk-mal-reconn" type="button" ${dis}>Reconnect</button>
                 <button class="tb-btn danger-outline" id="trk-mal-disc" type="button" ${dis}>Disconnect</button>`
              : `<button class="tb-btn accent" id="trk-mal-conn" type="button" ${dis}>Connect MyAnimeList</button>`}
            <button class="tb-btn" id="trk-mal-creds-toggle" type="button" ${dis}>${showCreds ? "Hide Credentials" : "API Credentials"}</button>
            <button class="tb-btn" id="trk-mal-cb-toggle" type="button" ${dis}>${showCallback ? "Hide Callback" : "Paste Callback"}</button>
          </div>

          <div class="tracker-creds" id="trk-mal-creds-box" ${showCreds ? "" : "hidden"}>
            <input class="tracker-input" id="trk-mal-id" type="text" placeholder="MyAnimeList Client ID" value="${esc(t.malClientId || "")}" autocomplete="off" />
            <input class="tracker-input" id="trk-mal-secret" type="password" placeholder="${t.hasMalClientSecret ? "Client Secret saved (leave blank to keep)" : "Client Secret (optional)"}" autocomplete="off" />
            <div class="tracker-acct-actions">
              <button class="tb-btn accent" id="trk-mal-save-creds" type="button" ${dis}>Save Credentials</button>
              ${t.hasMalClientSecret ? `<button class="tb-btn" id="trk-mal-clear-secret" type="button" ${dis}>Clear Secret</button>` : ""}
            </div>
          </div>

          <div class="tracker-creds" id="trk-mal-cb-box" ${showCallback ? "" : "hidden"}>
            <p class="tracker-hint">If your browser redirected to localhost:8123 without finishing automatically, paste the full callback URL or code here.</p>
            <input class="tracker-input" id="trk-mal-callback" type="text" placeholder="http://localhost:8123/oauth/callback?code=..." autocomplete="off" />
            <div class="tracker-acct-actions">
              <button class="tb-btn accent" id="trk-mal-submit-cb" type="button" ${dis}>Finish MAL Login</button>
            </div>
          </div>
        </div>
      </div>

      <div class="tracker-section">
        <span class="tracker-label">Cross-Tracker Sync ${t.canCrossSync ? "" : "(connect both AniList &amp; MyAnimeList to enable)"}</span>
        <div class="tracker-sync-row">
          <button class="tb-btn" id="trk-sync-merge" type="button" ${syncDisabled}>Merge Both</button>
          <button class="tb-btn" id="trk-sync-al2mal" type="button" ${syncDisabled}>AniList → MAL</button>
          <button class="tb-btn" id="trk-sync-mal2al" type="button" ${syncDisabled}>MAL → AniList</button>
        </div>
        ${confirmHtml}
      </div>

      <div class="tracker-section">
        <div class="tracker-private-row">
          <div>
            <strong>Private Session Tracker (-nh)</strong>
            <div class="muted small">Remembered remote tracker choice for <code>-nh</code> mode. Local history &amp; Discord stay off.</div>
          </div>
          <select id="trk-private-select" ${dis}>
            ${[
              ["none", "none (local only)"],
              ["anilist", "anilist"],
              ["myanimelist", "myanimelist"],
              ["anilist+myanimelist", "anilist + myanimelist"],
            ].map(([val, lbl]) => `<option value="${val}" ${val === (t.privateTrackingRemote || "none") ? "selected" : ""}>${lbl}</option>`).join("")}
          </select>
        </div>
      </div>
    `;

    panel.querySelectorAll("[data-trk-mode]").forEach((btn) => {
      btn.onclick = () => trackerRequest("/api/tracker/config", { mode: btn.dataset.trkMode }, "Tracking mode updated");
    });

    const refBtn = $("#trk-refresh-btn");
    if (refBtn) refBtn.onclick = () => trackerRequest("/api/tracker/sync", { action: "refresh" }, "Library refreshed");

    const alConn = $("#trk-al-conn");
    if (alConn) alConn.onclick = () => {
      showToast("Opening browser for AniList sign-in…");
      trackerRequest("/api/tracker/connect", { provider: "anilist", force: false }, "AniList connected");
    };
    const alReconn = $("#trk-al-reconn");
    if (alReconn) alReconn.onclick = () => {
      showToast("Opening browser to reconnect AniList…");
      trackerRequest("/api/tracker/connect", { provider: "anilist", force: true }, "AniList reconnected");
    };
    const alDisc = $("#trk-al-disc");
    if (alDisc) alDisc.onclick = () => trackerRequest("/api/tracker/disconnect", { provider: "anilist" }, "AniList disconnected");

    const malConn = $("#trk-mal-conn");
    if (malConn) malConn.onclick = () => {
      const idEl = $("#trk-mal-id");
      const secEl = $("#trk-mal-secret");
      showToast("Opening browser for MyAnimeList sign-in…");
      trackerRequest("/api/tracker/connect", {
        provider: "myanimelist",
        force: false,
        malClientId: idEl ? idEl.value.trim() : "",
        malClientSecret: secEl ? secEl.value.trim() : "",
      }, "MyAnimeList connected");
    };
    const malReconn = $("#trk-mal-reconn");
    if (malReconn) malReconn.onclick = () => {
      showToast("Opening browser to reconnect MyAnimeList…");
      trackerRequest("/api/tracker/connect", { provider: "myanimelist", force: true }, "MyAnimeList reconnected");
    };
    const malDisc = $("#trk-mal-disc");
    if (malDisc) malDisc.onclick = () => trackerRequest("/api/tracker/disconnect", { provider: "myanimelist" }, "MyAnimeList disconnected");

    const credsToggle = $("#trk-mal-creds-toggle");
    if (credsToggle) credsToggle.onclick = () => {
      state.trackerShowMalCreds = !showCreds;
      renderTrackerPanel();
    };
    const cbToggle = $("#trk-mal-cb-toggle");
    if (cbToggle) cbToggle.onclick = () => {
      state.trackerShowMalCallback = !showCallback;
      renderTrackerPanel();
    };

    const saveCreds = $("#trk-mal-save-creds");
    if (saveCreds) saveCreds.onclick = () => {
      trackerRequest("/api/tracker/config", {
        updateMalCreds: true,
        malClientId: ($("#trk-mal-id")?.value || "").trim(),
        malClientSecret: ($("#trk-mal-secret")?.value || "").trim(),
      }, "MyAnimeList credentials saved");
    };
    const clearSecret = $("#trk-mal-clear-secret");
    if (clearSecret) clearSecret.onclick = () => {
      trackerRequest("/api/tracker/config", {
        updateMalCreds: true,
        malClientId: ($("#trk-mal-id")?.value || "").trim(),
        clearMalSecret: true,
      }, "Client secret cleared");
    };

    const submitCb = $("#trk-mal-submit-cb");
    if (submitCb) submitCb.onclick = () => {
      const cbVal = ($("#trk-mal-callback")?.value || "").trim();
      if (!cbVal) {
        showToast("Paste the MyAnimeList callback URL or code first");
        return;
      }
      trackerRequest("/api/tracker/connect", {
        provider: "myanimelist",
        callbackInput: cbVal,
      }, "MyAnimeList connected");
    };

    const mergeBtn = $("#trk-sync-merge");
    if (mergeBtn) mergeBtn.onclick = () => trackerRequest("/api/tracker/sync", { action: "merge" }, "Merged AniList & MyAnimeList");
    const al2mal = $("#trk-sync-al2mal");
    if (al2mal) al2mal.onclick = () => { state.pendingSyncConfirm = "anilist_to_mal"; renderTrackerPanel(); };
    const mal2al = $("#trk-sync-mal2al");
    if (mal2al) mal2al.onclick = () => { state.pendingSyncConfirm = "mal_to_anilist"; renderTrackerPanel(); };
    const confirmYes = $("#trk-confirm-yes");
    if (confirmYes) confirmYes.onclick = () => trackerRequest("/api/tracker/sync", { action: state.pendingSyncConfirm }, "Tracker sync completed");
    const confirmNo = $("#trk-confirm-no");
    if (confirmNo) confirmNo.onclick = () => { state.pendingSyncConfirm = null; renderTrackerPanel(); };

    const privSel = $("#trk-private-select");
    if (privSel) privSel.onchange = (e) => {
      state.settings.PrivateTrackingRemote = e.target.value;
      trackerRequest("/api/tracker/config", { privateTrackingRemote: e.target.value }, "Private session tracker updated");
    };
  }

  function renderSettings() {
    renderTrackerPanel();
    const tGrid = $("#settings-theme-grid");
    tGrid.innerHTML = "";
    state.themes.forEach((t) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `swatch ${t.name === state.settings.Theme ? "selected" : ""}`;
      btn.dataset.theme = t.name;
      btn.style.setProperty("--sw-bg", t.bg);
      btn.style.setProperty("--sw-fg", t.text);
      btn.style.setProperty("--sw-border", t.border);
      btn.style.setProperty("--sw-accent", t.accent);
      btn.innerHTML = `<span>${esc(t.name)}</span><span class="swatch-dots"><i style="background:${t.accent}"></i><i style="background:${t.accent2}"></i><i style="background:${t.badgeSub}"></i></span>`;
      btn.onclick = () => {
        applyTheme(t.name);
        saveSettings({ Theme: t.name }, `Theme switched to ${t.name}`);
      };
      tGrid.appendChild(btn);
    });

    const selects = [
      { key: "DefaultMode", label: "Default Launch Mode", opts: ["tui", "web", "rofi", "classic"] },
      { key: "StreamQuality", label: "Stream Quality", opts: ["best", "1080p", "720p", "480p", "360p", "worst"] },
      { key: "SubOrDub", label: "Preferred Audio", opts: ["sub", "dub"] },
      { key: "Player", label: "External Video Player", opts: ["mpv", "vlc", "iina"] },
      { key: "AnimeNameLanguage", label: "Anime Title Language", opts: ["english", "romaji"] },
    ];
    const toggles = [
      { key: "SkipOp", label: "Auto-Skip Openings (AniSkip)" },
      { key: "SkipEd", label: "Auto-Skip Endings (AniSkip)" },
      { key: "DiscordPresence", label: "Discord Rich Presence" },
      { key: "HideMatureContent", label: "Hide 18+ / Mature Content" },
    ];

    const form = $("#prefs-form");
    form.innerHTML = "";
    selects.forEach((s) => {
      const row = document.createElement("div");
      row.className = "pref-row";
      const cur = (state.settings[s.key] || s.opts[0]).toLowerCase();
      row.innerHTML = `<label>${esc(s.label)}</label><select>${s.opts.map((o) => `<option value="${o}" ${o === cur ? "selected" : ""}>${o}</option>`).join("")}</select>`;
      row.querySelector("select").onchange = (e) => saveSettings({ [s.key]: e.target.value }, `${s.label} → ${e.target.value}`);
      form.appendChild(row);
    });
    toggles.forEach((tg) => {
      const row = document.createElement("div");
      row.className = "pref-row";
      row.innerHTML = `<label>${esc(tg.label)}</label><input type="checkbox" ${state.settings[tg.key] ? "checked" : ""} />`;
      row.querySelector("input").onchange = (e) => saveSettings({ [tg.key]: e.target.checked }, `${tg.label}: ${e.target.checked ? "ON" : "OFF"}`);
      form.appendChild(row);
    });
  }

  function wireEvents() {
    $("#brand-home").onclick = () => { state.searchItems = null; switchView("home"); renderHome(); };
    document.querySelectorAll(".nav-pill, .dock-btn").forEach((b) => { b.onclick = () => switchView(b.dataset.view); });
    document.querySelectorAll("[data-jump]").forEach((b) => { b.onclick = () => switchView(b.dataset.jump); });

    $("#search-mode-btn").onclick = () => {
      state.searchMode = state.searchMode === "anilist" ? "providers" : "anilist";
      $("#search-mode-btn").textContent = state.searchMode === "anilist" ? "AniList" : "Sources";
    };

    $("#search-form").onsubmit = async (e) => {
      e.preventDefault();
      const q = $("#search-input").value.trim();
      if (!q) return;
      switchView("home");
      $("#main-grid-title").textContent = `Searching "${q}"...`;
      try {
        const res = await api(`/api/search?q=${encodeURIComponent(q)}&mode=${state.searchMode}`);
        state.searchItems = res.items || [];
        state.searchQuery = q;
        renderHome();
      } catch (err) {
        showToast(`Search failed: ${err.message}`);
      }
    };

    $("#clear-search-btn").onclick = () => {
      state.searchItems = null;
      $("#search-input").value = "";
      renderHome();
    };

    $("#quick-theme-btn").onclick = () => {
      if (!state.themes.length) return;
      const curIdx = state.themes.findIndex((t) => t.name === state.settings.Theme);
      const next = state.themes[(curIdx + 1) % state.themes.length];
      applyTheme(next.name);
      saveSettings({ Theme: next.name }, `Theme → ${next.name}`);
    };

    $("#quit-btn").onclick = async () => {
      await fetch("/api/shutdown", { method: "POST" }).catch(() => {});
      showToast("Kaidy Web server stopped. You can close this window.");
    };

    $("#watch-back-btn").onclick = () => switchView(state.prevView || "home");
    $("#ep-range-select").onchange = (e) => { state.watch.rangeIdx = Number(e.target.value); renderEpisodePanel(); };
    $("#ep-filter-input").oninput = () => renderEpisodePanel();
    $("#lib-filter-input").oninput = () => renderLibraryGrid();

    $("#ep-prev-btn").onclick = () => {
      const eps = currentEpisodes();
      const idx = eps.findIndex((e) => e.Number === state.watch.episode);
      if (idx > 0) loadEpisodeStream(eps[idx - 1].Number);
    };
    $("#ep-next-btn").onclick = () => {
      const eps = currentEpisodes();
      const idx = eps.findIndex((e) => e.Number === state.watch.episode);
      if (idx >= 0 && idx < eps.length - 1) loadEpisodeStream(eps[idx + 1].Number);
    };
    $("#open-mpv-btn").onclick = () => {
      if (state.watch.anime) launchExternal(state.watch.anime, state.watch.episode, state.watch.audio);
    };
    $("#download-ep-btn").onclick = async () => {
      const a = state.watch.anime;
      if (!a) return;
      try {
        await api("/api/downloads/queue", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            AnimeTitle: animeTitle(a),
            ProviderID: a.ProviderID || "",
            ProviderName: a.ProviderName || "",
            MalID: a.MalID || 0,
            AnilistID: a.AnilistID || 0,
            EpisodeNumber: state.watch.episode,
            EpisodeLabel: String(state.watch.episode),
            Mode: state.watch.audio,
            Quality: state.settings.StreamQuality || "best",
          }),
        });
        showToast(`Queued download: ${animeTitle(a)} Ep ${state.watch.episode}`);
      } catch (err) {
        showToast(err.message);
      }
    };
    $("#mark-watched-btn").onclick = async () => {
      if (!state.watch.anime) return;
      try {
        await api("/api/progress", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ anime: state.watch.anime, progress: state.watch.episode }),
        });
        state.watch.anime.Progress = Math.max(state.watch.anime.Progress || 0, state.watch.episode);
        state.watch.markedCurrent = true;
        renderEpisodePanel();
        showToast(`Synced Ep ${state.watch.episode}`);
      } catch (err) {
        showToast(err.message);
      }
    };

    $("#dl-clear-btn").onclick = async () => {
      await api("/api/downloads/action", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ action: "clear" }) });
      refreshDownloads();
    };

    // AniSkip button + Auto-Skip + Auto-Progress at 85% + Auto-Next
    const video = $("#video-player");
    const skipBtn = $("#skip-btn");
    let activeSkipEnd = 0;
    skipBtn.onclick = () => { if (activeSkipEnd > 0) video.currentTime = activeSkipEnd; skipBtn.hidden = true; };

    video.ontimeupdate = () => {
      const t = video.currentTime || 0;
      const dur = video.duration || 0;
      const st = state.watch.skipTimes || {};
      const autoSkip = $("#opt-autoskip").checked;
      let matched = null;
      if (st.op && t >= st.op.start && t < st.op.end - 1) matched = { label: "Skip Intro →", end: st.op.end };
      else if (st.ed && t >= st.ed.start && t < st.ed.end - 1) matched = { label: "Skip Outro →", end: st.ed.end };

      if (matched) {
        activeSkipEnd = matched.end;
        if (autoSkip) {
          video.currentTime = matched.end;
          skipBtn.hidden = true;
        } else {
          skipBtn.textContent = matched.label;
          skipBtn.hidden = false;
        }
      } else {
        skipBtn.hidden = true;
      }

      if (!state.watch.markedCurrent && !state.privateMode && dur > 60 && (t / dur) >= 0.85 && state.watch.anime && state.watch.anime.AnilistID > 0) {
        state.watch.markedCurrent = true;
        api("/api/progress", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ anime: state.watch.anime, progress: state.watch.episode }),
        }).then(() => {
          state.watch.anime.Progress = Math.max(state.watch.anime.Progress || 0, state.watch.episode);
          renderEpisodePanel();
          showToast(`Auto-synced Ep ${state.watch.episode}`);
        }).catch(() => {});
      }
    };

    video.onended = () => {
      if ($("#opt-autonext").checked) {
        const eps = currentEpisodes();
        const idx = eps.findIndex((e) => e.Number === state.watch.episode);
        if (idx >= 0 && idx < eps.length - 1) loadEpisodeStream(eps[idx + 1].Number);
      }
    };
  }

  function renderHomeSkeletons() {
    $("#spotlight-wrap").innerHTML = `<div class="spotlight-skeleton"></div>`;
    $("#home-grid").innerHTML = Array.from({ length: 8 }, () => `<div class="skel-card"></div>`).join("");
  }

  async function init() {
    wireEvents();
    if ("serviceWorker" in navigator) {
      navigator.serviceWorker.register("./sw.js").catch(() => {});
    }

    // Instant first paint from localStorage cache (0ms on repeat opens!) while fresh data loads.
    let paintedCached = false;
    try {
      const cached = JSON.parse(localStorage.getItem("kaidy-web-home-v1") || "null");
      if (cached && Array.isArray(cached.trending) && cached.trending.length) {
        state.spotlight = cached.spotlight || cached.trending.slice(0, 6);
        state.trending = cached.trending;
        state.continueWatching = cached.continueWatching || [];
        renderHome();
        paintedCached = true;
      }
    } catch {}
    if (!paintedCached) renderHomeSkeletons();

    try {
      const [boot, home] = await Promise.all([api("/api/bootstrap"), api("/api/home")]);
      state.settings = boot.settings || {};
      state.tracker = boot.tracker || null;
      state.themes = boot.themes || [];
      state.privateMode = !!boot.privateMode;
      $("#ver-pill").textContent = `v${boot.version || "1.1.22"}`;
      $("#private-pill").hidden = !state.privateMode;
      applyTheme(state.settings.Theme || "kaidy");

      state.spotlight = home.spotlight || [];
      state.trending = home.trending || [];
      state.continueWatching = home.continueWatching || [];
      renderHome();
      resetSpotlightTimer();

      if (!state.privateMode && state.trending.length) {
        try {
          localStorage.setItem("kaidy-web-home-v1", JSON.stringify({
            spotlight: state.spotlight,
            trending: state.trending,
            continueWatching: state.continueWatching,
          }));
        } catch {}
      }
    } catch (err) {
      showToast(`Bootstrap error: ${err.message}`);
    }
  }

  init();
})();
