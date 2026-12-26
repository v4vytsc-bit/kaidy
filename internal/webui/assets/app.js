(() => {
  const state = {
    view: "home",
    prevView: "home",
    settings: {},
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
    sidebarMode: "airing",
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
    document.querySelectorAll(".nav-pill").forEach((b) => b.classList.toggle("active", b.dataset.view === next));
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
      }, 7000);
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
    renderSidebar();
  }

  function renderSidebar() {
    const list = $("#ranked-list");
    const items = state.sidebarMode === "watching"
      ? state.continueWatching
      : [...state.trending]
          .filter((a) => (a.CommunityScore || 0) > 0)
          .sort((a, b) => (b.CommunityScore || 0) - (a.CommunityScore || 0))
          .slice(0, 10);
    $("#sidebar-title").textContent = state.sidebarMode === "watching" ? "Watching" : "Top Rated";
    list.innerHTML = "";
    if (!items.length) {
      list.innerHTML = `<p class="muted small">Empty list.</p>`;
      return;
    }
    items.forEach((a) => {
      const row = document.createElement("div");
      row.className = "rank-item";
      const meta = [];
      if (a.CommunityScore > 0) meta.push(`★ ${a.CommunityScore.toFixed(1)}`);
      if (a.Progress > 0) meta.push(`Ep ${a.Progress}/${a.TotalEpisodes || "?"}`);
      else if (a.TotalEpisodes > 0) meta.push(`${a.TotalEpisodes} eps`);
      row.innerHTML = `
        <img class="rank-thumb" src="${esc(a.CoverURL || "./kaidy.png")}" alt="" loading="lazy" />
        <div>
          <div class="rank-title">${esc(animeTitle(a))}</div>
          <div class="rank-sub">${esc(meta.join(" · ") || a.Format || "TV")}</div>
        </div>
      `;
      row.onclick = () => openWatch(a);
      list.appendChild(row);
    });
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

  function renderSettings() {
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
      { key: "DefaultMode", label: "Default Launch Mode", opts: ["tui", "mui", "web", "rofi", "classic"] },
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
    document.querySelectorAll(".nav-pill").forEach((b) => { b.onclick = () => switchView(b.dataset.view); });
    document.querySelectorAll("[data-jump]").forEach((b) => { b.onclick = () => switchView(b.dataset.jump); });
    document.querySelectorAll("[data-side]").forEach((b) => {
      b.onclick = () => {
        state.sidebarMode = b.dataset.side;
        document.querySelectorAll("[data-side]").forEach((x) => x.classList.toggle("active", x === b));
        renderSidebar();
      };
    });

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
      state.themes = boot.themes || [];
      state.privateMode = !!boot.privateMode;
      $("#ver-pill").textContent = `v${boot.version || "1.1.22"}`;
      $("#private-pill").hidden = !state.privateMode;
      applyTheme(state.settings.Theme || "kaizen");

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
