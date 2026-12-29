(() => {
  const state = {
    view: "home",
    prevView: "home",
    navStack: [],
    viewScroll: { home: 0, search: 0, library: 0, downloads: 0, settings: 0 },
    lastBackAt: 0,
    lastLibraryFetchAt: 0,
    settings: {},
    tracker: null,
    trackerBusy: false,
    trackerShowAlCallback: false,
    trackerShowMalCreds: false,
    trackerShowMalCallback: false,
    trackerPollTimer: null,
    pendingSyncConfirm: null,
    themes: [],
    sources: { OrderMode: "auto", Sources: [] },
    sourcesBusy: false,
    sourcesSessionOnly: false,
    customOnlyMode: false,
    homeSourceLabel: "",
    ota: null,
    otaBusy: false,
    otaLastCheckAt: 0,
    otaCheckInFlight: false,
    apkBusy: false,
    apkProgress: null,
    showAddSource: false,
    sourceFormType: "web",
    sourceFormTemporary: false,
    sourceProbeBusy: false,
    sourceProbeRes: null,
    sourceSkipVerify: (() => {
      try { return localStorage.getItem("kaidy-web-skip-probe") === "1"; } catch { return false; }
    })(),
    privateMode: false,
    isAndroid: false,
    appVersion: "",
    supportEmail: "",
    supportDraft: { topic: "Bug Report", subject: "", message: "", includeDiag: true },
    lowEndMode: (() => {
      try { return localStorage.getItem("kaidy-low-end-mode") === "1"; } catch { return false; }
    })(),
    spotlightAnimating: false,
    playbackRate: 1,
    subtitlesEnabled: true,
    searchBackend: (() => {
      try { return localStorage.getItem("kaidy-web-search-backend") || ""; } catch { return ""; }
    })(),
    searchSort: (() => {
      try { return localStorage.getItem("kaidy-web-search-sort") || "relevance"; } catch { return "relevance"; }
    })(),
    spotlight: [],
    spotlightIdx: 0,
    spotlightTimer: null,
    spotlightKey: "",
    trending: [],
    continueWatching: [],
    searchItems: null,
    searchQuery: "",
    searchLoading: false,
    searchError: "",
    searchSeq: 0,
    searchAbortCtrl: null,
    searchCache: {},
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
      providers: [],
      activeProvider: "",
      preferredProvider: "",
      serverProbeSeq: 0,
      probedAnimeKey: "",
      sessionSeq: 0,
      abortCtrl: null,
      skipTimes: {},
      markedCurrent: false,
      hasSubtitles: false,
      cues: [],
      epCuesCache: {},
      lastSubKey: "",
      subFetchFailed: false,
      subFetchSeq: 0,
      hls: null,
    },
    entryModal: {
      anime: null,
      status: "CURRENT",
      saving: false,
    },
    dlTimer: null,
  };

  const $ = (sel) => document.querySelector(sel);
  const esc = (s) => String(s || "").replace(/[&<>"']/g, (m) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[m]));
  const cleanSynopsis = (s) => String(s || "").replace(/<br\s*\/?>/gi, " ").replace(/<[^>]+>/g, "").replace(/\s+/g, " ").trim();
  const animeTitle = (a) => (a && (a.Title || a.EnglishTitle || a.RomajiTitle)) || "Unknown Anime";
  const SPEED_STEPS = [1, 1.25, 1.5, 2, 0.75];

  function fmtTime(sec) {
    const s = Math.max(0, Math.floor(sec || 0));
    const m = Math.floor(s / 60);
    const r = s % 60;
    return `${m}:${String(r).padStart(2, "0")}`;
  }

  function posStorageKey(anime, ep) {
    if (!anime) return "";
    const id = anime.AnilistID || anime.MalID || anime.ID || animeTitle(anime);
    return `kaidy-web-pos:${id}:ep${ep}`;
  }

  function getSavedPosition(anime, ep) {
    if (state.privateMode) return 0;
    const key = posStorageKey(anime, ep);
    if (!key) return 0;
    try {
      const val = Number(localStorage.getItem(key) || "0");
      return Number.isFinite(val) && val > 5 ? val : 0;
    } catch { return 0; }
  }

  function savePosition(anime, ep, sec) {
    if (state.privateMode || !anime || !Number.isFinite(sec) || sec < 5) return;
    const key = posStorageKey(anime, ep);
    if (!key) return;
    try { localStorage.setItem(key, String(Math.floor(sec))); } catch {}
  }

  function clearSavedPosition(anime, ep) {
    const key = posStorageKey(anime, ep);
    if (!key) return;
    try { localStorage.removeItem(key); } catch {}
  }

  function applyPlaybackRate(rate) {
    const r = SPEED_STEPS.includes(rate) ? rate : 1;
    state.playbackRate = r;
    const video = $("#video-player");
    if (video) video.playbackRate = r;
    const btn = $("#speed-btn");
    if (btn) btn.textContent = `${r}x`;
    try { localStorage.setItem("kaidy-web-speed", String(r)); } catch {}
  }

  let seekBadgeTimer = null;
  function showSeekBadge(delta) {
    const badge = $("#seek-badge");
    if (!badge) return;
    badge.textContent = delta < 0 ? `« ${Math.abs(delta)}s` : `${delta}s »`;
    badge.className = `seek-badge ${delta < 0 ? "left" : "right"}`;
    badge.hidden = false;
    clearTimeout(seekBadgeTimer);
    seekBadgeTimer = setTimeout(() => { badge.hidden = true; }, 650);
  }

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

  function applyLowEndMode(flag) {
    state.lowEndMode = !!flag;
    document.documentElement.dataset.lowEnd = state.lowEndMode ? "true" : "false";
    try { localStorage.setItem("kaidy-low-end-mode", state.lowEndMode ? "1" : "0"); } catch {}
    syncNavIndicators();
  }

  let cardRevealObserver = null;
  function observeRevealCards(container) {
    if (!container) return;
    const cards = Array.from(container.querySelectorAll(".anime-card"));
    if (!cards.length) return;
    if (state.lowEndMode || typeof IntersectionObserver === "undefined") {
      cards.forEach((c) => {
        c.classList.remove("reveal-pending");
        c.classList.add("reveal-shown");
      });
      return;
    }
    if (!cardRevealObserver) {
      cardRevealObserver = new IntersectionObserver((entries) => {
        let batchIdx = 0;
        entries.forEach((entry) => {
          if (!entry.isIntersecting) return;
          const el = entry.target;
          el.style.setProperty("--col", String(batchIdx % 4));
          batchIdx++;
          el.classList.remove("reveal-pending");
          el.classList.add("reveal-shown");
          cardRevealObserver.unobserve(el);
        });
      }, { rootMargin: "40px 0px -10px 0px", threshold: 0.04 });
    }
    const vh = window.innerHeight || 800;
    cards.forEach((card, idx) => {
      const rect = card.getBoundingClientRect();
      if (rect.top < vh + 60 && idx < 8) {
        // Above-the-fold cards cascade in immediately via CSS cardIn.
        card.classList.remove("reveal-pending", "reveal-shown");
      } else {
        card.classList.add("reveal-pending");
        cardRevealObserver.observe(card);
      }
    });
  }

  function ensureNavIndicator(navEl) {
    if (!navEl) return null;
    let ind = navEl.querySelector(":scope > .nav-indicator");
    if (!ind) {
      ind = document.createElement("span");
      ind.className = "nav-indicator";
      ind.setAttribute("aria-hidden", "true");
      navEl.prepend(ind);
    }
    return ind;
  }

  function syncNavIndicators() {
    [".main-nav", ".mobile-dock"].forEach((sel) => {
      const nav = $(sel);
      if (!nav) return;
      const ind = ensureNavIndicator(nav);
      if (!ind) return;
      const activeBtn = nav.querySelector(".nav-pill.active, .dock-btn.active");
      if (!activeBtn || activeBtn.offsetWidth === 0 || state.lowEndMode) {
        ind.style.opacity = "0";
        return;
      }
      ind.style.width = `${activeBtn.offsetWidth}px`;
      ind.style.transform = `translate3d(${activeBtn.offsetLeft}px, 0, 0)`;
      ind.style.opacity = "1";
    });
  }

  function setMobileDockHidden(hidden) {
    const dock = $(".mobile-dock");
    if (!dock) return;
    dock.classList.toggle("dock-hidden", !!hidden);
    document.body.classList.toggle("dock-is-hidden", !!hidden);
  }

  function pushNavHistory() {
    const snap = {
      view: state.view,
      scrollY: window.scrollY || 0,
      searchQuery: state.view === "search" ? state.searchQuery : "",
      searchItems: state.view === "search" && Array.isArray(state.searchItems) ? state.searchItems.slice() : null,
      watchAnime: state.view === "watch" && state.watch.anime ? { ...state.watch.anime } : null,
    };
    const top = state.navStack[state.navStack.length - 1];
    const sameWatch = snap.view === "watch" && top && top.view === "watch" &&
      top.watchAnime && snap.watchAnime && animeTitle(top.watchAnime) === animeTitle(snap.watchAnime);
    const sameSearch = snap.view === "search" && top && top.view === "search" &&
      top.searchQuery === snap.searchQuery;
    const sameOther = snap.view !== "watch" && snap.view !== "search" && top && top.view === snap.view;
    if (sameWatch || sameSearch || sameOther) {
      top.scrollY = snap.scrollY;
      return;
    }
    state.navStack.push(snap);
    if (state.navStack.length > 25) state.navStack.shift();
  }

  function switchView(next, opts = {}) {
    const prev = state.view;
    if (prev !== next) {
      if (!opts.fromBack && !opts.skipHistory) {
        pushNavHistory();
      }
      if (prev && prev !== "watch") {
        state.viewScroll[prev] = window.scrollY || 0;
      }
      if (next === "watch") state.prevView = prev;
      if (prev === "watch") {
        stopPlayer();
      }
    }
    state.view = next;
    document.querySelectorAll(".view").forEach((v) => {
      const active = v.id === `view-${next}`;
      v.classList.toggle("active", active);
      v.classList.toggle("view-back", active && !!opts.fromBack);
    });
    document.querySelectorAll(".nav-pill, .dock-btn").forEach((b) => b.classList.toggle("active", b.dataset.view === next));
    requestAnimationFrame(syncNavIndicators);
    setMobileDockHidden(next === "watch");
    if (next === "library") {
      renderLibraryPills();
      renderLibraryGrid();
      if (!state.lastLibraryFetchAt || (Date.now() - state.lastLibraryFetchAt) > 20000) {
        loadLibrary();
      }
    }
    if (next === "downloads") startDownloadPolling();
    else stopDownloadPolling();
    if (next === "settings") renderSettings();
    if (next !== "watch") maybeShowUpdatePopup();

    const targetY = typeof opts.scrollY === "number"
      ? opts.scrollY
      : (opts.restoreScroll ? (state.viewScroll[next] || 0) : 0);
    window.scrollTo(0, targetY);
  }

  function navigateBack() {
    // 0. Close Update Popup or Edit Library modal first if open.
    const updModal = $("#update-popup-modal");
    if (updModal && !updModal.hidden) {
      dismissUpdatePopup();
      return "handled";
    }
    const modal = $("#entry-modal");
    if (modal && !modal.hidden) {
      closeEntryEditor();
      return "handled";
    }
    // 1. Exit DOM fullscreen if active.
    const fsEl = document.fullscreenElement || document.webkitFullscreenElement;
    if (fsEl) {
      try {
        if (document.exitFullscreen) document.exitFullscreen();
        else if (document.webkitExitFullscreen) document.webkitExitFullscreen();
      } catch {}
      return "handled";
    }
    // 2. Pop the exact last page from navigation history stack.
    if (state.navStack.length > 0) {
      const prev = state.navStack.pop();
      if (prev.view === "watch" && prev.watchAnime) {
        openWatch(prev.watchAnime, { fromBack: true, scrollY: prev.scrollY });
        return "handled";
      }
      if (prev.view === "search") {
        state.searchItems = prev.searchItems || [];
        state.searchQuery = prev.searchQuery || "";
        state.searchLoading = false;
        state.searchError = "";
        const inp = $("#search-input");
        if (inp) inp.value = state.searchQuery;
        switchView("search", { fromBack: true, scrollY: prev.scrollY });
        renderSearchView();
        window.scrollTo(0, prev.scrollY || 0);
        return "handled";
      }
      if (prev.view === "home") {
        switchView("home", { fromBack: true, scrollY: prev.scrollY });
        renderHome();
        window.scrollTo(0, prev.scrollY || 0);
        return "handled";
      }
      switchView(prev.view || "home", { fromBack: true, scrollY: prev.scrollY });
      return "handled";
    }
    // 3. Fallbacks if history stack is empty (e.g. search or non-home tab).
    if (state.view === "watch") {
      switchView(state.prevView || "home", { fromBack: true, restoreScroll: true });
      return "handled";
    }
    if (state.view === "search") {
      const inp = $("#search-input");
      if (inp) inp.value = "";
      switchView("home", { fromBack: true, restoreScroll: true });
      renderHome();
      return "handled";
    }
    if (state.view !== "home") {
      switchView("home", { fromBack: true, restoreScroll: true });
      return "handled";
    }
    // 4. Root Home screen: double-back within 2s to exit app.
    const now = Date.now();
    if (now - state.lastBackAt < 2000) {
      return "exit";
    }
    state.lastBackAt = now;
    showToast("Press back again to exit");
    return "handled";
  }

  window.__kaidyHandleBack = navigateBack;

  function buildSpotlightSlideHTML(a, idx, isClone) {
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
    return `
      <div class="spot-slide" data-spot-idx="${idx}" ${isClone ? 'data-clone="1"' : ""}>
        <div class="spot-bg" style="background-image:url('${esc(cover)}')"></div>
        <div class="spot-scrim"></div>
        <div class="spot-content">
          <img class="spot-poster" src="${esc(cover)}" alt="${esc(title)}" draggable="false" />
          <div>
            <span class="spot-rank">#${idx + 1} Spotlight</span>
            <h1 class="spot-title">${esc(title)}</h1>
            <div class="spot-meta">${meta.join("")}</div>
            <p class="spot-syn">${esc(cleanSynopsis(a.Description) || (state.isAndroid ? "Stream right in Kaidy with AniSkip and AniList/MAL sync." : "Stream in-page or via MPV with AniSkip, Discord RPC, and AniList/MAL sync."))}</p>
            <div class="spot-actions desktop-spot-actions">
              <button class="cta-btn" data-spot-watch="${idx}" type="button">▶ Watch Now</button>
              ${state.isAndroid ? "" : `<button class="cta-btn secondary desktop-only" data-spot-mpv="${idx}" type="button">Open in MPV</button>`}
            </div>
          </div>
        </div>
      </div>
    `;
  }

  function updateSpotlightActiveUI(idx, restartFill = true) {
    const wrap = $("#spotlight-wrap");
    if (!wrap || !state.spotlight.length) return;
    const len = state.spotlight.length;
    const normIdx = ((idx % len) + len) % len;
    state.spotlightIdx = normIdx;

    wrap.querySelectorAll(".spot-dot").forEach((dot) => {
      const i = Number(dot.dataset.spot);
      const isAct = i === normIdx;
      dot.classList.toggle("active", isAct);
      dot.style.width = "";
      const fill = dot.querySelector(".spot-dot-fill");
      if (fill) {
        if (isAct && restartFill) {
          fill.classList.remove("running");
          void fill.offsetWidth;
          fill.classList.add("running");
        } else if (!isAct) {
          fill.classList.remove("running");
        }
      }
    });

    const track = $("#spot-track");
    if (track) {
      const slides = track.querySelectorAll(".spot-slide");
      const activeTrackPos = len > 1 ? normIdx + 1 : 0;
      slides.forEach((sl, sIdx) => {
        sl.classList.toggle("is-active", sIdx === activeTrackPos);
        sl.style.transform = "";
        sl.style.opacity = "";
      });
    }

    const mobWatch = $("#spot-watch-btn-mobile");
    if (mobWatch) mobWatch.onclick = () => { if (state.spotlight[normIdx]) openWatch(state.spotlight[normIdx]); };
  }

  function renderSpotlight() {
    const wrap = $("#spotlight-wrap");
    if (!wrap) return;
    if (!state.spotlight.length) {
      state.spotlightKey = "";
      wrap.innerHTML = `<div class="spotlight-skeleton">No trending spotlight titles available right now. Use Search above!</div>`;
      return;
    }

    const len = state.spotlight.length;
    const key = state.spotlight.map((x) => `${x.AnilistID || 0}:${animeTitle(x)}`).join("|");
    if (state.spotlightKey === key && $("#spot-track")) {
      updateSpotlightActiveUI(state.spotlightIdx, true);
      return;
    }

    state.spotlightKey = key;
    const idx = ((state.spotlightIdx % len) + len) % len;
    state.spotlightIdx = idx;
    state.spotlightAnimating = false;

    const slidesHtml = len > 1
      ? [
          buildSpotlightSlideHTML(state.spotlight[len - 1], len - 1, true),
          ...state.spotlight.map((item, i) => buildSpotlightSlideHTML(item, i, false)),
          buildSpotlightSlideHTML(state.spotlight[0], 0, true),
        ].join("")
      : buildSpotlightSlideHTML(state.spotlight[0], 0, false);

    const dots = state.spotlight.map((_, i) => `
      <button class="spot-dot ${i === idx ? "active" : ""}" data-spot="${i}" type="button" aria-label="Slide ${i + 1}">
        <i class="spot-dot-fill"></i>
      </button>
    `).join("");

    wrap.classList.remove("dragging", "paused");
    wrap.innerHTML = `
      <div class="spot-viewport">
        <div class="spot-track" id="spot-track">${slidesHtml}</div>
      </div>
      <div class="spot-nav">
        <div class="spot-dots">${dots}</div>
        <div class="spot-arrows-row">
          <button class="spot-arrow" id="spot-prev" type="button" aria-label="Previous">‹</button>
          <button class="cta-btn mobile-spot-watch" id="spot-watch-btn-mobile" type="button">▶ Watch Now</button>
          <button class="spot-arrow" id="spot-next" type="button" aria-label="Next">›</button>
        </div>
      </div>
      <div class="spot-drag-rail"><div class="spot-drag-fill" id="spot-drag-fill"></div></div>
    `;

    const track = $("#spot-track");
    if (track) {
      const trackPos = len > 1 ? idx + 1 : 0;
      track.style.transform = `translate3d(${-trackPos * 100}%, 0, 0)`;
    }

    wrap.querySelectorAll("[data-spot-watch]").forEach((btn) => {
      btn.onclick = () => {
        const i = Number(btn.dataset.spotWatch);
        if (state.spotlight[i]) openWatch(state.spotlight[i]);
      };
    });
    wrap.querySelectorAll("[data-spot-mpv]").forEach((btn) => {
      btn.onclick = () => {
        const i = Number(btn.dataset.spotMpv);
        const item = state.spotlight[i];
        if (item) launchExternal(item, Math.max(1, (item.Progress || 0) + 1), state.watch.audio);
      };
    });
    $("#spot-prev").onclick = () => goToSpotlight(state.spotlightIdx - 1, -1);
    $("#spot-next").onclick = () => goToSpotlight(state.spotlightIdx + 1, 1);
    wrap.querySelectorAll(".spot-dot").forEach((d) => {
      d.onclick = () => {
        const target = Number(d.dataset.spot);
        if (target === state.spotlightIdx) return;
        goToSpotlight(target, target > state.spotlightIdx ? 1 : -1);
      };
      const fill = d.querySelector(".spot-dot-fill");
      if (fill) {
        fill.addEventListener("animationend", () => {
          const wrapEl = $("#spotlight-wrap");
          if (
            state.view === "home" &&
            !state.spotlightAnimating &&
            state.spotlight.length > 1 &&
            d.classList.contains("active") &&
            wrapEl && !wrapEl.classList.contains("dragging")
          ) {
            goToSpotlight(state.spotlightIdx + 1, 1);
          }
        });
      }
    });

    updateSpotlightActiveUI(idx, true);
  }

  function goToSpotlight(targetRaw, dirHint = 0) {
    const len = state.spotlight.length;
    if (len < 2 || state.spotlightAnimating) return;
    const track = $("#spot-track");
    if (!track) return;

    const curIdx = state.spotlightIdx;
    const normTarget = ((targetRaw % len) + len) % len;
    let targetTrackPos = normTarget + 1;
    let wrapped = false;
    if (curIdx === len - 1 && normTarget === 0 && dirHint >= 0) {
      targetTrackPos = len + 1;
      wrapped = true;
    } else if (curIdx === 0 && normTarget === len - 1 && dirHint <= 0) {
      targetTrackPos = 0;
      wrapped = true;
    }

    state.spotlightAnimating = true;
    const slides = track.querySelectorAll(".spot-slide");
    const curPos = curIdx + 1;
    slides.forEach((sl, sIdx) => {
      sl.classList.add("slide-anim");
      if (sIdx === targetTrackPos) {
        sl.classList.add("is-active");
        sl.style.transform = "scale(1)";
        sl.style.opacity = "1";
      } else if (sIdx === curPos) {
        sl.classList.remove("is-active");
        sl.style.transform = "scale(0.95)";
        sl.style.opacity = "0.55";
      }
    });

    const wrap = $("#spotlight-wrap");
    if (wrap) {
      wrap.querySelectorAll(".spot-dot").forEach((dot) => {
        const i = Number(dot.dataset.spot);
        const isAct = i === normTarget;
        dot.classList.toggle("active", isAct);
        dot.style.width = "";
        const fill = dot.querySelector(".spot-dot-fill");
        if (fill) fill.classList.remove("running");
      });
    }

    track.classList.remove("snapping");
    track.classList.add("animating");
    track.style.transform = `translate3d(${-targetTrackPos * 100}%, 0, 0)`;

    let finished = false;
    const finish = () => {
      if (finished) return;
      finished = true;
      track.classList.remove("animating", "snapping");
      slides.forEach((sl) => {
        sl.classList.remove("slide-anim");
        sl.style.transform = "";
        sl.style.opacity = "";
      });
      if (wrapped) {
        const realPos = normTarget + 1;
        track.style.transform = `translate3d(${-realPos * 100}%, 0, 0)`;
      }
      state.spotlightAnimating = false;
      updateSpotlightActiveUI(normTarget, true);
    };
    track.addEventListener("transitionend", (ev) => {
      if (ev.target === track) finish();
    }, { once: true });
    setTimeout(finish, state.lowEndMode ? 240 : 620);
  }

  function animateSpotlightStep(dir) {
    goToSpotlight(state.spotlightIdx + dir, dir);
  }

  function resetSpotlightTimer() {
    clearInterval(state.spotlightTimer);
    state.spotlightTimer = null;
    const wrap = $("#spotlight-wrap");
    if (wrap && $("#spot-track")) {
      updateSpotlightActiveUI(state.spotlightIdx, true);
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
          ${showPlus ? `<span class="card-meta-actions"><button class="card-edit-btn" type="button" title="Edit status, rating &amp; dates">✎</button><button class="card-plus-btn" type="button" title="Increment progress">+1</button></span>` : ``}
        </div>
        ${showProgress || a.Progress > 0 ? `<div class="prog-track"><div class="prog-fill" style="width:${pct}%"></div></div>` : ``}
      </div>
    `;
    const imgEl = card.querySelector(".card-poster");
    if (imgEl && !imgEl.complete && !state.lowEndMode) {
      imgEl.classList.add("img-loading");
      imgEl.addEventListener("load", () => imgEl.classList.remove("img-loading"), { once: true });
      imgEl.addEventListener("error", () => imgEl.classList.remove("img-loading"), { once: true });
    }
    card.onclick = (e) => {
      if (e.target.closest(".card-plus-btn, .card-edit-btn")) return;
      openWatch(a);
    };
    const editBtn = card.querySelector(".card-edit-btn");
    if (editBtn) {
      editBtn.onclick = (e) => {
        e.stopPropagation();
        openEntryEditor(a);
      };
    }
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

  function normalizeMatchText(s) {
    return String(s || "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, " ")
      .trim();
  }

  function scoreTitleMatch(anime, query) {
    const q = normalizeMatchText(query);
    if (!q) return 0;
    const qTokens = q.split(/\s+/).filter(Boolean);
    const titles = [anime.Title, anime.EnglishTitle, anime.RomajiTitle]
      .map(normalizeMatchText)
      .filter(Boolean);
    let best = 0;
    for (const t of titles) {
      if (t === q) return 1000;
      if (t.startsWith(q + " ") || t.startsWith(q + ":") || t.startsWith(q)) {
        best = Math.max(best, 700);
        continue;
      }
      if (t.includes(" " + q + " ") || t.endsWith(" " + q)) {
        best = Math.max(best, 500);
        continue;
      }
      if (t.includes(q)) {
        best = Math.max(best, 350);
        continue;
      }
      if (qTokens.length > 0) {
        let hits = 0;
        for (const tok of qTokens) {
          if (t.includes(tok)) hits++;
        }
        if (hits === qTokens.length) best = Math.max(best, 250);
        else if (hits > 0) best = Math.max(best, 100);
      }
    }
    return best;
  }

  function sortSearchItems(items, query, sortMode) {
    const indexed = items.map((item, idx) => ({ item, idx }));
    const scoreOf = (a) => (a.CommunityScore > 0 ? a.CommunityScore : (a.Score || 0));
    const yearOf = (a) => Number(a.Year) || 0;
    const epsOf = (a) => Number(a.TotalEpisodes) || 0;

    if (sortMode === "rating") {
      indexed.sort((a, b) => (scoreOf(b.item) - scoreOf(a.item)) || (a.idx - b.idx));
    } else if (sortMode === "year-desc") {
      indexed.sort((a, b) => (yearOf(b.item) - yearOf(a.item)) || (scoreOf(b.item) - scoreOf(a.item)) || (a.idx - b.idx));
    } else if (sortMode === "year-asc") {
      indexed.sort((a, b) => ((yearOf(a.item) || 9999) - (yearOf(b.item) || 9999)) || (scoreOf(b.item) - scoreOf(a.item)));
    } else if (sortMode === "episodes") {
      indexed.sort((a, b) => (epsOf(b.item) - epsOf(a.item)) || (scoreOf(b.item) - scoreOf(a.item)));
    } else {
      // "relevance" — exact/prefix match tier first, then server popularity order (idx) & score
      indexed.sort((a, b) => (scoreTitleMatch(b.item, query) - scoreTitleMatch(a.item, query)) || (a.idx - b.idx) || (scoreOf(b.item) - scoreOf(a.item)));
    }
    return indexed.map((x) => x.item);
  }

  function isCustomOnlySources() {
    const list = (state.sources && Array.isArray(state.sources.Sources)) ? state.sources.Sources : [];
    let hasCustom = false;
    let hasBuiltIn = false;
    for (const s of list) {
      if (!s || !s.Enabled) continue;
      if (s.Custom) hasCustom = true;
      else hasBuiltIn = true;
    }
    return hasCustom && !hasBuiltIn;
  }

  async function refreshHomeFeed(force = false) {
    if (force) {
      try { localStorage.removeItem("kaidy-web-home-v1"); } catch {}
    }
    const url = force ? "/api/home?refresh=1" : "/api/home";
    const home = await api(url);
    state.homeSourceLabel = home.sourceLabel || "";
    state.customOnlyMode = typeof home.customOnlyMode === "boolean" ? home.customOnlyMode : isCustomOnlySources();
    state.spotlight = home.spotlight || [];
    state.trending = home.trending || [];
    state.continueWatching = state.customOnlyMode ? [] : (home.continueWatching || []);
    if (!state.privateMode && state.trending.length && !state.customOnlyMode) {
      try {
        localStorage.setItem("kaidy-web-home-v1", JSON.stringify({
          spotlight: state.spotlight,
          trending: state.trending,
          continueWatching: state.continueWatching,
        }));
      } catch {}
    }
    renderHome();
    resetSpotlightTimer();
  }

  async function refreshCurrentView(showFeedback = true) {
    try {
      if (state.view === "library") {
        const lib = await api("/api/library");
        state.library = lib || state.library;
        renderLibraryPills();
        renderLibraryGrid();
      } else if (state.view === "settings") {
        const [setRes, srcRes] = await Promise.all([api("/api/settings"), api("/api/sources")]);
        if (setRes && setRes.settings) state.settings = setRes.settings;
        if (srcRes && srcRes.sources) state.sources = srcRes.sources;
        state.customOnlyMode = isCustomOnlySources();
        renderSettings();
      } else if (state.view === "search" && state.searchQuery) {
        await runSearch(state.searchQuery, { skipHistory: true, force: true });
      } else {
        await refreshHomeFeed(true);
      }
      if (showFeedback) showToast("Refreshed");
    } catch (err) {
      if (showFeedback) showToast(`Refresh failed: ${err.message}`);
    }
  }

  function findInstantLocalMatches(query) {
    const q = normalizeMatchText(query);
    if (!q || q.length < 2) return [];
    const customOnly = state.customOnlyMode || isCustomOnlySources();
    const pool = [...(state.trending || []), ...(state.spotlight || [])];
    if (!customOnly && state.library) {
      Object.values(state.library).forEach((arr) => {
        if (Array.isArray(arr)) pool.push(...arr);
      });
    }
    const seen = new Set();
    const hits = [];
    for (const item of pool) {
      if (!item) continue;
      const key = `${item.AnilistID || 0}|${item.MalID || 0}|${item.ProviderID || ""}|${normalizeMatchText(animeTitle(item))}`;
      if (seen.has(key)) continue;
      if (scoreTitleMatch(item, q) >= 250) {
        seen.add(key);
        hits.push(item);
        if (hits.length >= 12) break;
      }
    }
    return sortSearchItems(hits, query, state.searchSort);
  }

  function renderSearchView() {
    const q = state.searchQuery || "";
    const crumbTitle = $("#search-crumb-title");
    const pageTitle = $("#search-page-title");
    const countPill = $("#search-count-pill");
    const sortSel = $("#search-sort-select");
    const grid = $("#search-grid");
    if (!grid) return;

    if (crumbTitle) crumbTitle.textContent = q ? `Search: "${q}"` : "Search";
    if (sortSel) {
      sortSel.value = state.searchSort || "relevance";
      sortSel.disabled = state.searchLoading && !(state.searchItems && state.searchItems.length);
    }

    if (state.searchLoading) {
      const prelim = Array.isArray(state.searchItems) ? state.searchItems : [];
      if (pageTitle) pageTitle.textContent = `Searching "${q}"…`;
      if (countPill) {
        countPill.textContent = prelim.length ? `${prelim.length} instant · loading more…` : "Searching…";
        countPill.hidden = false;
      }
      grid.innerHTML = "";
      prelim.forEach((a, idx) => {
        const card = makeAnimeCard(a);
        card.style.setProperty("--i", String(idx));
        grid.appendChild(card);
      });
      const skelCount = prelim.length ? Math.max(2, 6 - prelim.length) : 8;
      for (let i = 0; i < skelCount; i++) {
        const sk = document.createElement("div");
        sk.className = "skel-card";
        grid.appendChild(sk);
      }
      return;
    }

    if (state.searchError) {
      if (pageTitle) pageTitle.textContent = `Search: "${q}"`;
      if (countPill) {
        countPill.textContent = "Failed";
        countPill.hidden = false;
      }
      grid.innerHTML = `
        <div class="search-state-card">
          <div>Search failed: ${esc(state.searchError)}</div>
          <div class="search-state-actions">
            <button class="cta-btn" id="search-retry-btn" type="button">↻ Retry Search</button>
            <button class="chip-btn" id="search-empty-home-btn" type="button">← Back to Home</button>
          </div>
        </div>
      `;
      const retryBtn = $("#search-retry-btn");
      if (retryBtn) retryBtn.onclick = () => runSearch(q, { skipHistory: true, force: true });
      const homeBtn = $("#search-empty-home-btn");
      if (homeBtn) homeBtn.onclick = () => navigateBack();
      return;
    }

    const items = sortSearchItems(state.searchItems || [], q, state.searchSort);
    if (pageTitle) pageTitle.textContent = q ? `Results for "${q}"` : "Search Results";
    if (countPill) {
      countPill.textContent = `${items.length} ${items.length === 1 ? "result" : "results"}`;
      countPill.hidden = false;
    }

    grid.innerHTML = "";
    if (!items.length) {
      grid.innerHTML = `
        <div class="search-state-card">
          <div>No results found for "${esc(q)}". Try another title or refresh.</div>
          <div class="search-state-actions">
            <button class="chip-btn" id="search-retry-btn" type="button">↻ Try Again</button>
            <button class="chip-btn" id="search-empty-home-btn" type="button">← Back to Home</button>
          </div>
        </div>
      `;
      const retryBtn = $("#search-retry-btn");
      if (retryBtn) retryBtn.onclick = () => runSearch(q, { skipHistory: true, force: true });
      const homeBtn = $("#search-empty-home-btn");
      if (homeBtn) homeBtn.onclick = () => navigateBack();
      return;
    }

    items.forEach((a, idx) => {
      const card = makeAnimeCard(a);
      card.style.setProperty("--i", String(idx));
      grid.appendChild(card);
    });
    observeRevealCards(grid);
  }

  async function runSearch(rawQuery, opts = {}) {
    const q = String(rawQuery || "").trim();
    if (!q) return;

    const inp = $("#search-input");
    if (inp) {
      inp.value = q;
      inp.blur();
    }

    // If switching from another view or from a different search query, record history so Back works cleanly.
    if (!opts.skipHistory) {
      if (state.view !== "search" || (state.searchQuery && state.searchQuery !== q)) {
        pushNavHistory();
      }
    }

    const useProviders = state.customOnlyMode || isCustomOnlySources() || state.searchBackend === "providers";
    const modeParam = useProviders ? "providers" : "catalog";
    const cacheKey = `${modeParam}|${q.toLowerCase()}`;
    const cached = !opts.force && state.searchCache[cacheKey];
    if (cached && (Date.now() - cached.at) < 180000) {
      if (state.searchAbortCtrl) {
        try { state.searchAbortCtrl.abort(); } catch {}
      }
      state.searchSeq++;
      state.searchQuery = q;
      state.searchLoading = false;
      state.searchError = "";
      state.searchItems = cached.items.slice();
      switchView("search", { skipHistory: true, scrollY: 0 });
      renderSearchView();
      return;
    }

    if (state.searchAbortCtrl) {
      try { state.searchAbortCtrl.abort(); } catch {}
    }
    const ctrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    state.searchAbortCtrl = ctrl;
    const seq = ++state.searchSeq;
    let timedOut = false;
    const searchWatchdog = setTimeout(() => {
      timedOut = true;
      if (ctrl) {
        try { ctrl.abort(); } catch {}
      }
    }, 26000);

    state.searchQuery = q;
    state.searchLoading = true;
    state.searchError = "";
    state.searchItems = findInstantLocalMatches(q);

    switchView("search", { skipHistory: true, scrollY: 0 });
    renderSearchView();

    const refreshFlag = opts.force ? "&refresh=1" : "";
    try {
      const res = await api(
        `/api/search?q=${encodeURIComponent(q)}&mode=${modeParam}${refreshFlag}`,
        ctrl ? { signal: ctrl.signal } : {}
      );
      clearTimeout(searchWatchdog);
      if (seq !== state.searchSeq) return;
      const items = res.items || [];
      state.searchItems = items;
      state.searchLoading = false;
      state.searchError = "";
      if (items.length) {
        const keys = Object.keys(state.searchCache);
        if (keys.length >= 40) state.searchCache = {};
        state.searchCache[cacheKey] = { items: items.slice(), at: Date.now() };
      }
      renderSearchView();
    } catch (err) {
      clearTimeout(searchWatchdog);
      if (seq !== state.searchSeq) return;
      state.searchLoading = false;
      state.searchError = timedOut ? "Search timed out (26s)" : (err && err.message ? err.message : "Could not load search results");
      renderSearchView();
    }
  }

  function renderHome() {
    const spotWrap = $("#spotlight-wrap");
    const contSec = $("#continue-section");
    const contRow = $("#continue-row");
    const customOnly = state.customOnlyMode || isCustomOnlySources();
    spotWrap.hidden = false;
    renderSpotlight();
    if (!customOnly && state.continueWatching.length) {
      contSec.hidden = false;
      contRow.innerHTML = "";
      state.continueWatching.forEach((a, idx) => {
        const card = makeAnimeCard(a, { showProgress: true });
        card.style.setProperty("--i", String(idx));
        contRow.appendChild(card);
      });
    } else {
      contSec.hidden = true;
    }

    const items = state.trending;
    let defaultHeading = "Trending Now";
    if (state.homeSourceLabel && state.homeSourceLabel.toLowerCase() !== "anilist" && state.homeSourceLabel.toLowerCase() !== "trending") {
      defaultHeading = customOnly ? `Custom Source · ${state.homeSourceLabel}` : `Catalog · ${state.homeSourceLabel}`;
    }
    $("#main-grid-title").textContent = defaultHeading;

    const grid = $("#home-grid");
    grid.innerHTML = "";
    if (!items.length) {
      grid.innerHTML = `<p class="muted">No items loaded yet. Pull down or tap Refresh.</p>`;
    } else {
      items.forEach((a, idx) => {
        const card = makeAnimeCard(a);
        card.style.setProperty("--i", String(idx));
        grid.appendChild(card);
      });
      observeRevealCards(grid);
    }
  }

  async function openWatch(animeItem, opts = {}) {
    if (!opts.fromBack && state.view === "watch" && state.watch.anime && animeTitle(state.watch.anime) !== animeTitle(animeItem)) {
      pushNavHistory();
      stopPlayer();
    }
    state.watch.anime = { ...animeItem };
    state.watch.subEps = [];
    state.watch.dubEps = [];
    state.watch.streams = [];
    state.watch.providers = [];
    state.watch.activeProvider = "";
    state.watch.preferredProvider = "";
    state.watch.probedAnimeKey = "";
    state.watch.skipTimes = {};
    state.watch.markedCurrent = false;
    state.watch.rangeIdx = 0;
    state.watch.audio = (state.settings.SubOrDub || "sub").toLowerCase() === "dub" ? "dub" : "sub";
    switchView("watch", opts);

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
    const watchSeq = state.watch.sessionSeq;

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
      if (resolvedEp !== targetEp) {
        await loadEpisodeStream(resolvedEp);
      }
    } catch (err) {
      if (watchSeq !== state.watch.sessionSeq || state.view !== "watch") return;
      showPlayerOverlay(`Failed to load episodes: ${err.message}`, true);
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
        if (state.watch.audio === btn.dataset.audio) return;
        state.watch.audio = btn.dataset.audio;
        state.watch.providers = [];
        state.watch.probedAnimeKey = "";
        state.watch.preferredProvider = "";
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
    slice.forEach((ep, idx) => {
      const btn = document.createElement("button");
      btn.style.setProperty("--i", String(idx));
      btn.type = "button";
      btn.className = "ep-tile";
      if (ep.Number <= prog) btn.classList.add("watched");
      if (ep.Number === state.watch.episode) btn.classList.add("active");
      btn.textContent = ep.Label || String(ep.Number);
      btn.onclick = () => loadEpisodeStream(ep.Number);
      grid.appendChild(btn);
    });
  }

  function showPlayerOverlay(msg, canRetry = false) {
    $("#player-status").textContent = msg;
    const sp = $("#player-spinner");
    if (sp) sp.hidden = !!canRetry;
    const rb = $("#player-retry-btn");
    if (rb) rb.hidden = !canRetry;
    $("#player-overlay").hidden = false;
  }

  function hidePlayerOverlay() {
    $("#player-overlay").hidden = true;
  }

  function stopPlayer() {
    state.watch.sessionSeq++;
    state.watch.serverProbeSeq++;
    state.watch.subFetchSeq++;
    if (state.watch.abortCtrl) {
      try { state.watch.abortCtrl.abort(); } catch {}
      state.watch.abortCtrl = null;
    }
    const video = $("#video-player");
    if (state.watch.hls) {
      try { state.watch.hls.stopLoad(); } catch {}
      try { state.watch.hls.detachMedia(); } catch {}
      try { state.watch.hls.destroy(); } catch {}
      state.watch.hls = null;
    }
    if (video) {
      video.onloadedmetadata = null;
      video.onerror = null;
      video.muted = true;
      try { video.pause(); } catch {}
      video.removeAttribute("src");
      video.src = "";
      video.innerHTML = "";
      try { video.load(); } catch {}
    }
    state.watch.cues = [];
    state.watch.lastSubKey = "";
    const subOv = $("#sub-overlay");
    if (subOv) { subOv.hidden = true; subOv.innerHTML = ""; }
    const skipBtn = $("#skip-btn");
    if (skipBtn) skipBtn.hidden = true;
    if (!state.isAndroid) {
      fetch("/api/presence", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ active: false }) }).catch(() => {});
    }
  }

  async function loadEpisodeStream(epNo, opts = {}) {
    if (state.watch.abortCtrl) {
      try { state.watch.abortCtrl.abort(); } catch {}
    }
    const ctrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    state.watch.abortCtrl = ctrl;
    const seq = ++state.watch.sessionSeq;
    let resolveTimeoutHit = false;
    const resolveWatchdog = setTimeout(() => {
      resolveTimeoutHit = true;
      if (ctrl) {
        try { ctrl.abort(); } catch {}
      }
    }, 38000);

    state.watch.episode = epNo;
    state.watch.markedCurrent = false;
    state.watch.skipTimes = {};
    $("#skip-btn").hidden = true;
    if (!opts.quiet) renderEpisodePanel();

    const targetProvider = opts.provider !== undefined
      ? opts.provider
      : (state.watch.preferredProvider || "");

    showPlayerOverlay(
      targetProvider
        ? `Loading ${targetProvider} (Episode ${epNo})...`
        : `Resolving Episode ${epNo} (${state.watch.audio.toUpperCase()})...`
    );

    const resolveWith = async (provName) => api("/api/stream/resolve", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      signal: ctrl ? ctrl.signal : undefined,
      body: JSON.stringify({
        anime: state.watch.anime,
        episode: epNo,
        mode: state.watch.audio,
        quality: state.settings.StreamQuality || "best",
        provider: provName || "",
      }),
    });

    try {
      const skipPromise = api(`/api/aniskip?malId=${state.watch.anime.MalID || 0}&anilistId=${state.watch.anime.AnilistID || 0}&episode=${epNo}`, {
        signal: ctrl ? ctrl.signal : undefined,
      }).catch(() => ({}));
      let streamRes;
      try {
        streamRes = await resolveWith(targetProvider);
      } catch (provErr) {
        if (seq !== state.watch.sessionSeq || state.view !== "watch") return;
        if (targetProvider && opts.provider === undefined) {
          state.watch.preferredProvider = "";
          streamRes = await resolveWith("");
        } else {
          throw provErr;
        }
      }
      clearTimeout(resolveWatchdog);
      if (seq !== state.watch.sessionSeq || state.view !== "watch") return;
      const skipRes = await skipPromise;
      if (seq !== state.watch.sessionSeq || state.view !== "watch") return;

      state.watch.streams = streamRes.streams || [];
      state.watch.streamIdx = streamRes.selectedIdx || 0;
      state.watch.activeProvider = streamRes.providerName || "";

      // Merge any newly confirmed providers into the stable list without shrinking or reordering existing working servers.
      const incoming = Array.isArray(streamRes.providers) ? streamRes.providers : [];
      const curList = state.watch.providers.slice();
      const seen = new Set(curList.map((p) => p.toLowerCase()));
      for (const p of incoming) {
        if (p && !seen.has(p.toLowerCase())) {
          seen.add(p.toLowerCase());
          curList.push(p);
        }
      }
      if (state.watch.activeProvider && !seen.has(state.watch.activeProvider.toLowerCase())) {
        curList.push(state.watch.activeProvider);
      }
      state.watch.providers = curList;

      state.watch.skipTimes = skipRes || {};
      if (streamRes.providerName) $("#watch-provider-pill").textContent = streamRes.providerName;
      renderServerPills();
      if (!state.watch.streams.length) {
        showPlayerOverlay(
          state.isAndroid
            ? "No streams found. Try switching SUB/DUB or tap Retry."
            : "No streams found. Try switching SUB/DUB or click Open in MPV.",
          true
        );
        return;
      }
      playSelectedStream(state.watch.streamIdx);
      const animeModeKey = `${animeTitle(state.watch.anime)}::${state.watch.audio}`;
      if (state.watch.probedAnimeKey !== animeModeKey) {
        probeWorkingServers(epNo, state.watch.audio, state.watch.activeProvider, animeModeKey);
      }
    } catch (err) {
      clearTimeout(resolveWatchdog);
      if (seq !== state.watch.sessionSeq || state.view !== "watch") return;
      const errMsg = resolveTimeoutHit ? "Timed out resolving stream (38s)" : (err && err.message ? err.message : "Stream failed");
      showPlayerOverlay(
        state.isAndroid
          ? `Stream failed: ${errMsg} — try another audio mode or Retry.`
          : `Stream failed: ${errMsg} — try another audio mode or Open in MPV.`,
        true
      );
    }
  }

  async function probeWorkingServers(epNo, mode, activeProvider, animeModeKey) {
    const seq = ++state.watch.serverProbeSeq;
    const anime = state.watch.anime;
    if (!anime) return;
    try {
      const res = await api("/api/stream/servers", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          anime,
          episode: epNo,
          mode,
          quality: state.settings.StreamQuality || "best",
          activeProvider: activeProvider || "",
        }),
      });
      if (seq !== state.watch.serverProbeSeq || state.view !== "watch" || state.watch.audio !== mode) return;
      if (Array.isArray(res.providers) && res.providers.length) {
        state.watch.probedAnimeKey = animeModeKey;
        const merged = [];
        const seen = new Set();
        for (const p of res.providers) {
          if (p && !seen.has(p.toLowerCase())) {
            seen.add(p.toLowerCase());
            merged.push(p);
          }
        }
        if (state.watch.activeProvider && !seen.has(state.watch.activeProvider.toLowerCase())) {
          merged.push(state.watch.activeProvider);
        }
        state.watch.providers = merged;
        renderServerPills();
      }
    } catch {}
  }

  function renderServerPills() {
    const wrap = $("#server-pills");
    wrap.innerHTML = "";
    const activeLow = (state.watch.activeProvider || "").toLowerCase();
    const list = state.watch.providers.length
      ? state.watch.providers
      : (state.watch.activeProvider ? [state.watch.activeProvider] : []);

    // Render servers in their fixed stable order; expand active server's stream pills in-place!
    let renderedActive = false;
    list.forEach((pName) => {
      if (pName.toLowerCase() === activeLow && state.watch.streams.length) {
        renderedActive = true;
        state.watch.streams.forEach((st, i) => {
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = `pill ${i === state.watch.streamIdx ? "active" : ""}`;
          btn.textContent = st.label;
          btn.onclick = () => playSelectedStream(i);
          wrap.appendChild(btn);
        });
      } else {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "pill";
        btn.textContent = pName;
        btn.title = `Switch server to ${pName}`;
        btn.onclick = () => {
          const vid = $("#video-player");
          if (vid && vid.currentTime > 5 && state.watch.anime) {
            savePosition(state.watch.anime, state.watch.episode, vid.currentTime);
          }
          state.watch.preferredProvider = pName;
          loadEpisodeStream(state.watch.episode, { provider: pName });
        };
        wrap.appendChild(btn);
      }
    });

    if (!renderedActive) {
      state.watch.streams.forEach((st, i) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = `pill ${i === state.watch.streamIdx ? "active" : ""}`;
        btn.textContent = st.label;
        btn.onclick = () => playSelectedStream(i);
        wrap.appendChild(btn);
      });
    }
  }

  function parseVTTTimestamp(ts) {
    const clean = String(ts || "").trim().replace(",", ".");
    const parts = clean.split(":").map(Number);
    if (parts.some((n) => !Number.isFinite(n))) return NaN;
    if (parts.length === 3) return parts[0] * 3600 + parts[1] * 60 + parts[2];
    if (parts.length === 2) return parts[0] * 60 + parts[1];
    return NaN;
  }

  function parseWebVTT(raw) {
    const text = String(raw || "").replace(/^\uFEFF/, "").replace(/\r\n/g, "\n").replace(/\r/g, "\n");
    const blocks = text.split(/\n{2,}/);
    const cues = [];
    const seen = new Set();
    for (const block of blocks) {
      const lines = block.split("\n").map((l) => l.trimEnd());
      const arrowIdx = lines.findIndex((l) => l.includes("-->"));
      if (arrowIdx < 0) continue;
      const timing = lines[arrowIdx].split("-->");
      if (timing.length < 2) continue;
      const start = parseVTTTimestamp(timing[0].trim().split(/\s+/)[0]);
      const end = parseVTTTimestamp(timing[1].trim().split(/\s+/)[0]);
      if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) continue;
      const rawText = lines.slice(arrowIdx + 1).join("\n")
        .replace(/<[^>]+>/g, "")
        .replace(/&amp;/g, "&")
        .replace(/&lt;/g, "<")
        .replace(/&gt;/g, ">")
        .replace(/&quot;/g, '"')
        .replace(/&#39;/g, "'")
        .replace(/&nbsp;/g, " ")
        .trim();
      if (!rawText) continue;
      const key = `${Math.round(start * 10)}|${Math.round(end * 10)}|${rawText}`;
      if (seen.has(key)) continue;
      seen.add(key);
      cues.push({ start, end, text: rawText });
    }
    cues.sort((a, b) => a.start - b.start);
    return cues;
  }

  function isNativeVideoFullscreen() {
    const video = $("#video-player");
    const fsEl = document.fullscreenElement || document.webkitFullscreenElement;
    return !!(video && (fsEl === video || video.webkitDisplayingFullscreen));
  }

  function renderSubOverlay(t) {
    const ov = $("#sub-overlay");
    if (!ov) return;
    if (!state.subtitlesEnabled || isNativeVideoFullscreen() || !state.watch.cues.length) {
      if (!ov.hidden) ov.hidden = true;
      if (state.watch.lastSubKey !== "") {
        state.watch.lastSubKey = "";
        ov.innerHTML = "";
      }
      return;
    }
    const active = [];
    for (let i = 0; i < state.watch.cues.length; i++) {
      const c = state.watch.cues[i];
      if (c.start > t) break;
      if (t >= c.start && t <= c.end) {
        if (!active.includes(c.text)) active.push(c.text);
      }
    }
    if (!active.length) {
      if (!ov.hidden) ov.hidden = true;
      if (state.watch.lastSubKey !== "") {
        state.watch.lastSubKey = "";
        ov.innerHTML = "";
      }
      return;
    }
    const nextKey = active.join("\n---\n");
    if (nextKey !== state.watch.lastSubKey) {
      state.watch.lastSubKey = nextKey;
      ov.innerHTML = active.map((txt) => `<span class="sub-cue">${esc(txt)}</span>`).join("");
    }
    if (ov.hidden) ov.hidden = false;
  }

  function syncNativeFullscreenTrack(video) {
    if (!video) return;
    const st = state.watch.streams[state.watch.streamIdx];
    const wantNative = !!(st && st.subtitleUrl && state.subtitlesEnabled && (isNativeVideoFullscreen() || state.watch.subFetchFailed));
    const existing = video.querySelector('track[data-kaidy-sub="1"]');
    if (wantNative) {
      if (!existing) {
        const track = document.createElement("track");
        track.dataset.kaidySub = "1";
        track.kind = "subtitles";
        track.label = "English";
        track.srclang = "en";
        track.src = st.subtitleUrl;
        track.default = true;
        track.addEventListener("load", () => {
          if (track.track) track.track.mode = "showing";
        });
        video.appendChild(track);
      }
      if (video.textTracks) {
        Array.from(video.textTracks).forEach((tr) => {
          tr.mode = (tr.label === "English" && tr.language === "en") ? "showing" : "disabled";
        });
      }
    } else {
      if (existing) existing.remove();
      if (video.textTracks) {
        Array.from(video.textTracks).forEach((tr) => {
          tr.mode = "disabled";
        });
      }
    }
  }

  function syncSubtitleTracks(video, hls) {
    const ccBtn = $("#cc-btn");
    const enabled = !!state.subtitlesEnabled;
    const st = state.watch.streams[state.watch.streamIdx];
    const hasExternal = !!(st && st.subtitleUrl);
    const hasParsedCues = state.watch.cues.length > 0;
    let foundAny = hasExternal || hasParsedCues;

    if (hls && Array.isArray(hls.subtitleTracks) && hls.subtitleTracks.length > 0) {
      foundAny = true;
      if (!hasExternal) {
        let pickIdx = hls.subtitleTracks.findIndex((tr) => {
          const lang = String(tr.lang || "").toLowerCase();
          const name = String(tr.name || "").toLowerCase();
          return (tr.default || tr.autoselect) && (lang.startsWith("en") || name.includes("english") || name.includes("eng"));
        });
        if (pickIdx < 0) {
          pickIdx = hls.subtitleTracks.findIndex((tr) => {
            const lang = String(tr.lang || "").toLowerCase();
            const name = String(tr.name || "").toLowerCase();
            return lang.startsWith("en") || name.includes("english") || name.includes("eng");
          });
        }
        if (pickIdx < 0) pickIdx = 0;
        if (hls.subtitleTrack !== pickIdx) {
          hls.subtitleTrack = pickIdx;
        }
        hls.subtitleDisplay = enabled;
      } else {
        hls.subtitleDisplay = false;
      }
    }

    if (hasExternal) {
      syncNativeFullscreenTrack(video);
    } else if (video && video.textTracks && video.textTracks.length > 0) {
      foundAny = true;
      Array.from(video.textTracks).forEach((tr, i) => {
        tr.mode = (enabled && i === 0) ? "showing" : "disabled";
      });
    }

    state.watch.hasSubtitles = foundAny;
    if (ccBtn) {
      if (!foundAny) {
        ccBtn.textContent = "CC: —";
        ccBtn.disabled = true;
        ccBtn.classList.remove("active");
      } else {
        ccBtn.textContent = enabled ? "CC: ON" : "CC: OFF";
        ccBtn.disabled = false;
        ccBtn.classList.toggle("active", enabled);
      }
    }
    if (video) renderSubOverlay(video.currentTime || 0);
  }

  function playSelectedStream(idx) {
    if (state.view !== "watch") return;
    const playSeq = state.watch.sessionSeq;
    state.watch.streamIdx = idx;
    renderServerPills();
    const st = state.watch.streams[idx];
    if (!st) return;

    state.subtitlesEnabled = state.watch.audio === "dub" ? !state.settings.DisableDubSubtitles : true;
    const epCueKey = `${animeTitle(state.watch.anime)}::ep${state.watch.episode}`;
    const cachedCues = state.watch.epCuesCache[epCueKey] || [];
    state.watch.cues = [];
    state.watch.lastSubKey = "";
    state.watch.subFetchFailed = false;
    const fetchSeq = ++state.watch.subFetchSeq;
    const subOv = $("#sub-overlay");
    if (subOv) { subOv.hidden = true; subOv.innerHTML = ""; }

    const video = $("#video-player");
    if (state.watch.hls) {
      try { state.watch.hls.stopLoad(); } catch {}
      try { state.watch.hls.detachMedia(); } catch {}
      try { state.watch.hls.destroy(); } catch {}
      state.watch.hls = null;
    }
    video.onloadedmetadata = null;
    video.onerror = null;
    video.muted = false;
    video.innerHTML = "";

    const attachExternalTrack = () => {
      video.querySelectorAll("track").forEach((el) => el.remove());
      if (st.subtitleUrl) {
        fetch(st.subtitleUrl)
          .then((r) => (r.ok ? r.text() : ""))
          .then((vtt) => {
            if (fetchSeq !== state.watch.subFetchSeq) return;
            const parsed = vtt ? parseWebVTT(vtt) : [];
            if (parsed.length > 0) {
              state.watch.cues = parsed;
              state.watch.epCuesCache[epCueKey] = parsed;
              state.watch.subFetchFailed = false;
            } else if (cachedCues.length > 0) {
              state.watch.cues = cachedCues;
              state.watch.subFetchFailed = false;
            } else {
              state.watch.subFetchFailed = true;
            }
            syncSubtitleTracks(video, state.watch.hls);
          })
          .catch(() => {
            if (fetchSeq !== state.watch.subFetchSeq) return;
            if (cachedCues.length > 0) {
              state.watch.cues = cachedCues;
              state.watch.subFetchFailed = false;
            } else {
              state.watch.subFetchFailed = true;
            }
            syncSubtitleTracks(video, state.watch.hls);
          });
      } else if (cachedCues.length > 0) {
        // Keep working subtitles when switching to another server for the same episode.
        state.watch.cues = cachedCues;
      }
      syncSubtitleTracks(video, state.watch.hls);
    };

    const restorePlayback = () => {
      video.playbackRate = state.playbackRate || 1;
      const saved = getSavedPosition(state.watch.anime, state.watch.episode);
      if (saved > 5 && (!Number.isFinite(video.duration) || saved < video.duration - 15)) {
        try { video.currentTime = saved; } catch {}
        showToast(`Resumed from ${fmtTime(saved)}`);
      }
    };

    if (st.isHls && window.Hls && window.Hls.isSupported()) {
      const hls = new window.Hls({ enableWorker: true, renderTextTracksNatively: true });
      state.watch.hls = hls;
      hls.loadSource(st.streamUrl);
      hls.attachMedia(video);
      attachExternalTrack();
      hls.on(window.Hls.Events.MANIFEST_PARSED, () => {
        if (playSeq !== state.watch.sessionSeq || state.view !== "watch") {
          try { hls.destroy(); } catch {}
          video.pause();
          return;
        }
        hidePlayerOverlay();
        restorePlayback();
        syncSubtitleTracks(video, hls);
        video.play().catch(() => {});
      });
      hls.on(window.Hls.Events.SUBTITLE_TRACKS_UPDATED, () => {
        if (playSeq !== state.watch.sessionSeq || state.view !== "watch") return;
        syncSubtitleTracks(video, hls);
      });
      hls.on(window.Hls.Events.ERROR, (_, data) => {
        if (playSeq !== state.watch.sessionSeq || state.view !== "watch") return;
        if (data.fatal) {
          if (idx + 1 < state.watch.streams.length) {
            showPlayerOverlay(`Trying next stream (${idx + 2}/${state.watch.streams.length})...`);
            playSelectedStream(idx + 1);
            return;
          }
          const detail = data.response && data.response.code ? ` (HTTP ${data.response.code})` : (data.details ? ` (${data.details})` : "");
          showPlayerOverlay(
            state.isAndroid
              ? `Stream error${detail} — switch Server below or tap Retry.`
              : `Stream error${detail} — switch Server below or click Open in MPV.`,
            true
          );
        }
      });
    } else {
      video.src = st.streamUrl;
      attachExternalTrack();
      video.onloadedmetadata = () => {
        if (playSeq !== state.watch.sessionSeq || state.view !== "watch") {
          video.pause();
          return;
        }
        hidePlayerOverlay();
        restorePlayback();
        syncSubtitleTracks(video, null);
        video.play().catch(() => {});
      };
      video.onerror = () => {
        if (playSeq !== state.watch.sessionSeq || state.view !== "watch") return;
        if (idx + 1 < state.watch.streams.length) {
          showPlayerOverlay(`Trying next stream (${idx + 2}/${state.watch.streams.length})...`);
          playSelectedStream(idx + 1);
          return;
        }
        showPlayerOverlay(
          state.isAndroid
            ? "Could not decode this stream — switch Server below or tap Retry."
            : "Browser cannot decode this stream — click Open in MPV.",
          true
        );
      };
    }

    if (!state.isAndroid) {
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

  function fmtDateInput(d) {
    if (!d || !d.Year) return "";
    const y = String(d.Year).padStart(4, "0");
    const m = String(d.Month || 1).padStart(2, "0");
    const day = String(d.Day || 1).padStart(2, "0");
    return `${y}-${m}-${day}`;
  }

  function parseDateInput(val) {
    const s = String(val || "").trim();
    const m = s.match(/^(\d{4})-(\d{2})-(\d{2})$/);
    if (!m) return { Year: 0, Month: 0, Day: 0 };
    return { Year: Number(m[1]), Month: Number(m[2]), Day: Number(m[3]) };
  }

  function todayISO() {
    const now = new Date();
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
  }

  function findLibraryMatch(animeItem) {
    if (!animeItem) return null;
    const cats = ["Watching", "Planning", "Completed", "Paused", "Dropped", "Rewatching"];
    for (const c of cats) {
      const list = state.library[c] || [];
      const hit = list.find((x) =>
        (animeItem.AnilistID > 0 && x.AnilistID === animeItem.AnilistID) ||
        (animeItem.MalID > 0 && x.MalID === animeItem.MalID)
      );
      if (hit) return hit;
    }
    return null;
  }

  function updateEntryScoreLabel(val) {
    const el = $("#entry-score-val");
    if (!el) return;
    const num = Number(val) || 0;
    el.textContent = num > 0 ? `★ ${num.toFixed(num % 1 === 0 ? 0 : 1)} / 10` : "Unrated";
  }

  function setEntryModalStatus(status) {
    const st = String(status || "CURRENT").toUpperCase();
    state.entryModal.status = st;
    document.querySelectorAll("[data-entry-status]").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.entryStatus === st);
    });
  }

  function openEntryEditor(rawAnime) {
    if (!rawAnime) return;
    if (state.privateMode) {
      showToast("Tracker editing is disabled in Private (-nh) mode");
      return;
    }
    const libHit = findLibraryMatch(rawAnime);
    const a = libHit ? { ...rawAnime, ...libHit } : { ...rawAnime };
    if ((a.AnilistID || 0) <= 0 && (a.MalID || 0) <= 0) {
      showToast("This anime has no AniList or MyAnimeList ID to track");
      return;
    }

    state.entryModal.anime = a;
    state.entryModal.saving = false;
    $("#entry-modal-title").textContent = animeTitle(a);
    $("#entry-modal-poster").src = a.CoverURL || "./kaidy.png";
    const trkLabel = (state.tracker && state.tracker.displayName) || "Local only";
    $("#entry-modal-tracker").textContent = `Sync: ${trkLabel}`;

    const status = (a.ListStatus || (a.ListCategory ? ({
      Watching: "CURRENT",
      Planning: "PLANNING",
      Completed: "COMPLETED",
      Paused: "PAUSED",
      Dropped: "DROPPED",
      Rewatching: "REPEATING",
    }[a.ListCategory] || "CURRENT") : "CURRENT")).toUpperCase();
    setEntryModalStatus(status);

    const total = Number(a.TotalEpisodes) || 0;
    $("#entry-total-hint").textContent = total > 0 ? `/ ${total}` : "";
    const progInput = $("#entry-prog-input");
    progInput.value = String(a.Progress || 0);
    if (total > 0) progInput.max = String(total);
    else progInput.removeAttribute("max");
    $("#entry-prog-max").hidden = total <= 0;

    $("#entry-rep-input").value = String(a.Repeat || 0);

    const score = Math.max(0, Math.min(10, Number(a.Score) || 0));
    $("#entry-score-slider").value = String(score);
    updateEntryScoreLabel(score);

    $("#entry-start-date").value = fmtDateInput(a.StartedAt);
    $("#entry-end-date").value = fmtDateInput(a.CompletedAt);

    const saveBtn = $("#entry-modal-save");
    saveBtn.disabled = false;
    saveBtn.textContent = "✓ Save Changes";

    $("#entry-modal").hidden = false;
  }

  function closeEntryEditor() {
    const modal = $("#entry-modal");
    if (modal) modal.hidden = true;
    state.entryModal.anime = null;
    state.entryModal.saving = false;
  }

  async function saveEntryEditor() {
    const a = state.entryModal.anime;
    if (!a || state.entryModal.saving) return;
    state.entryModal.saving = true;
    const saveBtn = $("#entry-modal-save");
    saveBtn.disabled = true;
    saveBtn.textContent = "Saving…";

    const total = Number(a.TotalEpisodes) || 0;
    let progress = Math.max(0, parseInt($("#entry-prog-input").value || "0", 10) || 0);
    if (total > 0 && progress > total) progress = total;
    const repeat = Math.max(0, parseInt($("#entry-rep-input").value || "0", 10) || 0);
    const score = Math.max(0, Math.min(10, parseFloat($("#entry-score-slider").value || "0") || 0));
    const status = state.entryModal.status || "CURRENT";
    const startedAt = parseDateInput($("#entry-start-date").value);
    const completedAt = parseDateInput($("#entry-end-date").value);

    try {
      await api("/api/tracker/entry", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          AnilistID: a.AnilistID || 0,
          MalID: a.MalID || 0,
          Title: animeTitle(a),
          Status: status,
          Progress: progress,
          TotalEpisodes: total,
          Score: score,
          Repeat: repeat,
          StartedAt: startedAt,
          CompletedAt: completedAt,
        }),
      });
      if (state.watch.anime && (
        (a.AnilistID > 0 && state.watch.anime.AnilistID === a.AnilistID) ||
        (a.MalID > 0 && state.watch.anime.MalID === a.MalID)
      )) {
        state.watch.anime.ListStatus = status;
        state.watch.anime.Progress = progress;
        state.watch.anime.Score = score;
        state.watch.anime.Repeat = repeat;
        state.watch.anime.StartedAt = startedAt;
        state.watch.anime.CompletedAt = completedAt;
        if (state.view === "watch") renderEpisodePanel();
      }
      const statusLabels = {
        CURRENT: "Watching",
        PLANNING: "Plan to Watch",
        COMPLETED: "Completed",
        PAUSED: "Paused",
        DROPPED: "Dropped",
        REPEATING: "Rewatching",
      };
      showToast(`Saved: ${statusLabels[status] || status}${score > 0 ? ` · ★ ${score}` : ""} · Ep ${progress}`);
      closeEntryEditor();
      state.lastLibraryFetchAt = 0;
      await refreshAfterTrackerChange();
      if (state.view === "library") {
        renderLibraryPills();
        renderLibraryGrid();
      }
    } catch (err) {
      showToast(`Save failed: ${err.message}`);
      saveBtn.disabled = false;
      saveBtn.textContent = "✓ Save Changes";
      state.entryModal.saving = false;
    }
  }

  async function loadLibrary() {
    try {
      state.library = await api("/api/library");
      state.lastLibraryFetchAt = Date.now();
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
    items.forEach((a, idx) => {
      const card = makeAnimeCard(a, { showProgress: true, showPlus: true });
      card.style.setProperty("--i", String(idx));
      grid.appendChild(card);
    });
    observeRevealCards(grid);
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
      state.searchCache = {};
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
      if (state.view === "home") renderHome();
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

      // Trigger a follow-up check after bootstrap completes if initial check hasn't resolved yet.
      setTimeout(() => silentCheckForUpdates(false), 2200);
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
      if (state.tracker && (state.tracker.pendingAniListAuth || state.tracker.pendingMalAuth)) {
        startTrackerAuthPoll();
      } else {
        stopTrackerAuthPoll();
      }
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

  function stopTrackerAuthPoll() {
    if (state.trackerPollTimer) {
      clearInterval(state.trackerPollTimer);
      state.trackerPollTimer = null;
    }
  }

  async function refreshTrackerStatusLive() {
    try {
      const prevAL = !!(state.tracker && state.tracker.aniListConnected);
      const prevMAL = !!(state.tracker && state.tracker.myAnimeListConnected);
      const prevPending = !!(state.tracker && (state.tracker.pendingAniListAuth || state.tracker.pendingMalAuth));
      const prevErr = (state.tracker && state.tracker.lastAuthError) || "";
      const st = await api("/api/tracker");
      if (!st || !st.tracker) return;
      state.tracker = st.tracker;
      const t = state.tracker;
      const stillPending = !!(t.pendingAniListAuth || t.pendingMalAuth);
      if ((!prevAL && t.aniListConnected) || (!prevMAL && t.myAnimeListConnected) || (prevPending && !stillPending && (t.aniListConnected || t.myAnimeListConnected))) {
        if (!stillPending) {
          stopTrackerAuthPoll();
          showToast(!prevAL && t.aniListConnected ? "AniList connected & library synced!" : "MyAnimeList connected & library synced!");
          await refreshAfterTrackerChange();
        }
      } else if (t.lastAuthError && t.lastAuthError !== prevErr) {
        stopTrackerAuthPoll();
        showToast(t.lastAuthError);
      } else if (!stillPending) {
        stopTrackerAuthPoll();
      }
      renderTrackerPanel();
    } catch {}
  }

  function startTrackerAuthPoll() {
    stopTrackerAuthPoll();
    state.trackerPollTimer = setInterval(() => {
      refreshTrackerStatusLive();
    }, 2000);
  }

  window.__kaidyRefreshTracker = () => {
    refreshTrackerStatusLive();
  };
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && state.tracker && (state.tracker.pendingAniListAuth || state.tracker.pendingMalAuth)) {
      refreshTrackerStatusLive();
    }
  });
  window.addEventListener("focus", () => {
    if (state.tracker && (state.tracker.pendingAniListAuth || state.tracker.pendingMalAuth)) {
      refreshTrackerStatusLive();
    }
  });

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

    const showAlCallback = state.trackerShowAlCallback || t.pendingAniListAuth;
    const showCreds = state.trackerShowMalCreds || !t.hasMalClientId;
    const showCallback = state.trackerShowMalCallback || t.pendingMalAuth;
    const syncDisabled = busy || !t.canCrossSync ? "disabled" : "";
    const pendingALUrl = t.pendingAniListAuth && t.pendingAuthUrl ? t.pendingAuthUrl : "";
    const pendingMALUrl = t.pendingMalAuth && !t.pendingAniListAuth && t.pendingAuthUrl ? t.pendingAuthUrl : "";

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

      ${t.lastAuthError ? `<div class="probe-box err" style="margin-bottom:0.85rem"><strong>Sign-in error:</strong> ${esc(t.lastAuthError)}</div>` : ""}

      <div class="tracker-accounts">
        <div class="tracker-acct-card">
          <div class="tracker-acct-head">
            <strong>AniList</strong>
            <span class="status-badge ${t.aniListConnected ? "ok" : (t.pendingAniListAuth ? "warn" : "muted")}">${t.aniListConnected ? "Connected" : (t.pendingAniListAuth ? "Login pending" : "Not connected")}</span>
          </div>
          <p class="tracker-hint">Opens AniList in your browser and redirects back to Kaidy automatically.</p>
          <div class="tracker-acct-actions">
            ${t.aniListConnected
              ? `<button class="tb-btn" id="trk-al-reconn" type="button" ${dis}>Reconnect</button>
                 <button class="tb-btn danger-outline" id="trk-al-disc" type="button" ${dis}>Disconnect</button>`
              : `<button class="tb-btn accent" id="trk-al-conn" type="button" ${dis}>Connect AniList</button>`}
            ${pendingALUrl ? `<a class="tb-btn" href="${esc(pendingALUrl)}" target="_blank" rel="noopener">Open Login Page ↗</a>` : ""}
            <button class="tb-btn" id="trk-al-cb-toggle" type="button" ${dis}>${showAlCallback ? "Hide Callback" : "Paste Callback"}</button>
          </div>

          <div class="tracker-creds" id="trk-al-cb-box" ${showAlCallback ? "" : "hidden"}>
            <p class="tracker-hint">If your browser did not return automatically after approving AniList, paste the full <code>localhost:8000</code> callback URL or code here.</p>
            <input class="tracker-input" id="trk-al-callback" type="text" placeholder="http://localhost:8000/oauth/callback?code=..." autocomplete="off" />
            <div class="tracker-acct-actions">
              <button class="tb-btn accent" id="trk-al-submit-cb" type="button" ${dis}>Finish AniList Login</button>
            </div>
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
            ${pendingMALUrl ? `<a class="tb-btn" href="${esc(pendingMALUrl)}" target="_blank" rel="noopener">Open Login Page ↗</a>` : ""}
            <button class="tb-btn" id="trk-mal-creds-toggle" type="button" ${dis}>${showCreds ? "Hide Credentials" : "API Credentials"}</button>
            <button class="tb-btn" id="trk-mal-cb-toggle" type="button" ${dis}>${showCallback ? "Hide Callback" : "Paste Callback"}</button>
          </div>

          <div class="tracker-creds" id="trk-mal-creds-box" ${showCreds ? "" : "hidden"}>
            <p class="tracker-hint">Create a free MAL app at <a href="https://myanimelist.net/apiconfig" target="_blank" rel="noopener" style="color:var(--accent)">myanimelist.net/apiconfig</a> with App Redirect URL <code>http://localhost:8123/oauth/callback</code>, then paste your Client ID below.</p>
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

      <div class="tracker-section desktop-only">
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
    const alCbToggle = $("#trk-al-cb-toggle");
    if (alCbToggle) alCbToggle.onclick = () => {
      state.trackerShowAlCallback = !showAlCallback;
      renderTrackerPanel();
    };
    const alSubmitCb = $("#trk-al-submit-cb");
    if (alSubmitCb) alSubmitCb.onclick = () => {
      const cbVal = ($("#trk-al-callback")?.value || "").trim();
      if (!cbVal) {
        showToast("Paste the AniList callback URL or code first");
        return;
      }
      trackerRequest("/api/tracker/connect", {
        provider: "anilist",
        callbackInput: cbVal,
      }, "AniList connected");
    };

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

  async function saveSourcesState(nextSources, toastMsg) {
    if (state.sourcesBusy) return;
    state.sourcesBusy = true;
    renderSourcesPanel();
    const payload = { ...nextSources, SessionOnly: !!state.sourcesSessionOnly };
    try {
      const res = await api("/api/sources", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (res.sources) state.sources = res.sources;
      state.searchCache = {};
      state.customOnlyMode = isCustomOnlySources();
      if (state.customOnlyMode) state.continueWatching = [];
      try { localStorage.removeItem("kaidy-web-home-v1"); } catch {}
      const suffix = state.sourcesSessionOnly ? " (session only)" : "";
      showToast((toastMsg || "Sources saved") + suffix);
      // Immediately refresh Home feed so newly added/enabled custom sources appear right away.
      refreshHomeFeed(true).catch(() => {});
    } catch (err) {
      showToast(`Sources error: ${err.message}`);
    } finally {
      state.sourcesBusy = false;
      renderSourcesPanel();
    }
  }

  function renderSourcesPanel() {
    const panel = $("#sources-panel");
    if (!panel) return;
    const st = state.sources || { OrderMode: "auto", Sources: [] };
    const list = Array.isArray(st.Sources) ? st.Sources : [];
    const dis = state.sourcesBusy ? "disabled" : "";
    const orderMode = (st.OrderMode || "auto").toLowerCase();

    const probeHtml = state.sourceProbeRes ? `
      <div class="probe-box ${state.sourceProbeRes.OK ? "ok" : "err"}">
        <strong>${state.sourceProbeRes.OK ? "✓ Website compatible" : "✕ Website probe failed"}</strong>
        ${state.sourceProbeRes.Reason ? ` — ${esc(state.sourceProbeRes.Reason)}` : ""}
        ${Array.isArray(state.sourceProbeRes.Samples) && state.sourceProbeRes.Samples.length
          ? `<div class="muted small" style="margin-top:0.25rem">Found: ${state.sourceProbeRes.Samples.slice(0, 4).map((x) => esc(x.Title)).join(", ")}</div>`
          : ""}
      </div>
    ` : "";

    const typeOpts = state.isAndroid
      ? [["web", "Website URL (Auto-Scrape)"], ["consumet", "Consumet API"]]
      : [["web", "Website URL (Auto-Scrape)"], ["consumet", "Consumet API"], ["command", "CLI Command"]];

    const addFormHtml = state.showAddSource ? `
      <div class="custom-source-form" id="custom-source-form">
        <div class="tracker-head">
          <strong>Add Custom Source</strong>
          <button class="tb-btn" id="src-cancel-add" type="button" ${dis}>Close</button>
        </div>
        <div class="custom-source-grid">
          <select class="tracker-input" id="src-new-type" ${dis}>
            ${typeOpts.map(([v, l]) => `<option value="${v}" ${v === state.sourceFormType ? "selected" : ""}>${l}</option>`).join("")}
          </select>
          <input class="tracker-input" id="src-new-name" type="text" placeholder="Source name (e.g. mysite)" value="${esc((state.sourceProbeRes && state.sourceProbeRes.Name) || "")}" autocomplete="off" />
        </div>
        ${state.sourceFormType === "command"
          ? `<input class="tracker-input" id="src-new-cmd" type="text" placeholder="Command template (e.g. my-provider-cli)" autocomplete="off" />`
          : `<div class="tb-group" style="width:100%">
               <input class="tracker-input" id="src-new-url" type="url" style="flex:1" placeholder="${state.sourceFormType === "web" ? "https://example-anime-site.com" : "https://your-consumet-api.example"}" value="${esc((state.sourceProbeRes && state.sourceProbeRes.BaseURL) || "")}" autocomplete="off" />
               ${state.sourceFormType === "web" ? `<button class="tb-btn" id="src-probe-btn" type="button" ${state.sourceProbeBusy ? "disabled" : ""}>${state.sourceProbeBusy ? "Testing…" : "Test & Auto-Fill"}</button>` : ""}
             </div>`}
        ${state.sourceFormType === "web" ? `
          <label class="toggle-chip" style="align-self:flex-start"><input type="checkbox" id="src-skip-verify" ${state.sourceSkipVerify ? "checked" : ""} /><span class="toggle-dot"></span>Skip strict 5-anime episode check</label>
        ` : ""}
        ${probeHtml}
        ${state.sourceFormType === "web" ? `
          <div class="custom-source-grid">
            <input class="tracker-input" id="src-new-spath" type="text" placeholder="Search path (optional, e.g. /search)" value="${esc((state.sourceProbeRes && state.sourceProbeRes.SearchPath) || "")}" autocomplete="off" />
            <input class="tracker-input" id="src-new-sparam" type="text" placeholder="Search param (optional, e.g. keyword)" value="${esc((state.sourceProbeRes && state.sourceProbeRes.SearchParam) || "")}" autocomplete="off" />
          </div>
        ` : ""}
        <div class="custom-source-grid">
          <input class="tracker-input" id="src-new-ref" type="text" placeholder="Referer header (optional)" autocomplete="off" />
          <input class="tracker-input" id="src-new-tok" type="text" placeholder="Auth token env var (optional)" autocomplete="off" />
        </div>
        <div class="tracker-section" style="margin-top:0.2rem">
          <span class="tracker-label">Keep this custom source?</span>
          <div class="tracker-mode-row">
            <button class="pill ${!state.sourceFormTemporary ? "active" : ""}" data-src-life="permanent" type="button" ${dis}>Permanent (Encrypted Save)</button>
            <button class="pill ${state.sourceFormTemporary ? "active" : ""}" data-src-life="temporary" type="button" ${dis}>Temporary (This Session Only)</button>
          </div>
          <p class="muted small" style="margin-top:0.35rem">${state.sourceFormTemporary ? "Temporary sources stay in memory only and disappear automatically when you close Kaidy." : "Permanent sources are encrypted with AES-256-GCM and stay saved across restarts."}</p>
        </div>
        <div class="tracker-acct-actions">
          <button class="tb-btn accent" id="src-save-new" type="button" ${dis}>+ Save Custom Source</button>
        </div>
      </div>
    ` : "";

    panel.innerHTML = `
      <div class="tracker-head">
        <div>
          <h2>Streaming Sources &amp; Custom Sources</h2>
          <p class="muted small">Enable, disable, reorder built-in providers, or add your own custom website / Consumet sources.</p>
        </div>
        <div class="tracker-head-actions">
          <button class="chip-btn" id="src-reset-stats" type="button" ${dis}>↻ Reset Stats</button>
          <button class="tb-btn accent" id="src-toggle-add" type="button" ${dis}>${state.showAddSource ? "Hide Form" : "+ Custom Source"}</button>
        </div>
      </div>

      <div class="tracker-section">
        <span class="tracker-label">Source Priority Order</span>
        <div class="tracker-mode-row">
          <button class="pill ${orderMode === "auto" ? "active" : ""}" data-src-order="auto" type="button" ${dis}>Smart Auto</button>
          <button class="pill ${orderMode === "manual" ? "active" : ""}" data-src-order="manual" type="button" ${dis}>Manual Order</button>
        </div>
        <label class="toggle-chip" style="margin-top:0.65rem;align-self:flex-start"><input type="checkbox" id="src-session-only" ${state.sourcesSessionOnly ? "checked" : ""} ${dis} /><span class="toggle-dot"></span>Don't save source changes (this session only)</label>
      </div>

      ${addFormHtml}

      <div class="sources-list">
        ${list.length ? list.map((src, idx) => {
          const statsBits = [];
          if (src.Custom) statsBits.push(`custom · ${src.Type || "web"}`);
          if (src.BaseURL) statsBits.push(src.BaseURL);
          if (src.AvgLatencyMs > 0) statsBits.push(`${src.AvgLatencyMs}ms`);
          if ((src.Successes || 0) + (src.Failures || 0) > 0) statsBits.push(`${src.SuccessRate}% ok`);
          return `
            <div class="source-row ${src.Enabled ? "" : "disabled"}">
              <div class="source-main">
                <input type="checkbox" data-src-toggle="${idx}" ${src.Enabled ? "checked" : ""} ${dis} aria-label="Toggle ${esc(src.Name)}" />
                <div class="source-info">
                  <div class="source-title-line">
                    <strong>${esc(src.Name)}</strong>
                    ${src.Custom ? `<span class="meta-pill sub">Custom</span>` : ""}
                    ${src.Custom && src.Temporary ? `<span class="meta-pill temp">Temporary</span>` : ""}
                    <span class="status-badge ${src.Healthy === false ? "warn" : "ok"}">${src.Healthy === false ? "Degraded" : "Ready"}</span>
                  </div>
                  ${statsBits.length ? `<div class="source-sub">${esc(statsBits.join(" · "))}</div>` : ""}
                </div>
              </div>
              <div class="source-actions">
                <button class="src-icon-btn" data-src-up="${idx}" type="button" title="Move up" ${dis || idx === 0 ? "disabled" : ""}>↑</button>
                <button class="src-icon-btn" data-src-down="${idx}" type="button" title="Move down" ${dis || idx === list.length - 1 ? "disabled" : ""}>↓</button>
                ${src.Custom ? `<button class="src-icon-btn danger" data-src-del="${idx}" type="button" title="Remove custom source" ${dis}>✕</button>` : ""}
              </div>
            </div>
          `;
        }).join("") : `<p class="muted small">No sources loaded yet.</p>`}
      </div>
    `;

    panel.querySelectorAll("[data-src-order]").forEach((btn) => {
      btn.onclick = () => {
        const next = { ...st, OrderMode: btn.dataset.srcOrder, Sources: list.slice() };
        saveSourcesState(next, `Source order → ${btn.dataset.srcOrder}`);
      };
    });

    const resetBtn = $("#src-reset-stats");
    if (resetBtn) {
      resetBtn.onclick = async () => {
        try {
          const res = await api("/api/sources/reset-stats", { method: "POST" });
          if (res.sources) state.sources = res.sources;
          renderSourcesPanel();
          showToast("Source telemetry reset");
        } catch (err) {
          showToast(err.message);
        }
      };
    }

    const sessionOnlyCb = $("#src-session-only");
    if (sessionOnlyCb) {
      sessionOnlyCb.onchange = () => {
        state.sourcesSessionOnly = sessionOnlyCb.checked;
        showToast(
          state.sourcesSessionOnly
            ? "Session-only mode ON — source changes won't be saved after closing"
            : "Source changes will be saved normally"
        );
      };
    }

    const addBtn = $("#src-toggle-add");
    if (addBtn) addBtn.onclick = () => { state.showAddSource = !state.showAddSource; state.sourceProbeRes = null; renderSourcesPanel(); };
    const cancelAdd = $("#src-cancel-add");
    if (cancelAdd) cancelAdd.onclick = () => { state.showAddSource = false; state.sourceProbeRes = null; renderSourcesPanel(); };

    const typeSel = $("#src-new-type");
    if (typeSel) typeSel.onchange = (e) => { state.sourceFormType = e.target.value; state.sourceProbeRes = null; renderSourcesPanel(); };

    const skipVerifyCb = $("#src-skip-verify");
    if (skipVerifyCb) {
      skipVerifyCb.onchange = () => {
        state.sourceSkipVerify = skipVerifyCb.checked;
        try { localStorage.setItem("kaidy-web-skip-probe", state.sourceSkipVerify ? "1" : "0"); } catch {}
        saveSettings({ SkipSourceVerify: state.sourceSkipVerify }, state.sourceSkipVerify ? "Strict check skipped (saved)" : "Strict check enabled (saved)");
      };
    }

    panel.querySelectorAll("[data-src-life]").forEach((btn) => {
      btn.onclick = () => {
        state.sourceFormTemporary = btn.dataset.srcLife === "temporary";
        renderSourcesPanel();
      };
    });

    const probeBtn = $("#src-probe-btn");
    if (probeBtn) {
      probeBtn.onclick = async () => {
        const rawUrl = ($("#src-new-url")?.value || "").trim();
        if (!rawUrl) { showToast("Enter a website URL first"); return; }
        state.sourceProbeBusy = true;
        renderSourcesPanel();
        try {
          const res = await api("/api/sources/probe", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ url: rawUrl, skipCheck: !!state.sourceSkipVerify }),
          });
          state.sourceProbeRes = res.result || null;
          showToast(state.sourceProbeRes && state.sourceProbeRes.OK ? "Website verified & auto-filled!" : "Probe finished");
        } catch (err) {
          showToast(`Probe failed: ${err.message}`);
        } finally {
          state.sourceProbeBusy = false;
          renderSourcesPanel();
        }
      };
    }

    const saveNewBtn = $("#src-save-new");
    if (saveNewBtn) {
      saveNewBtn.onclick = () => {
        const name = ($("#src-new-name")?.value || "").trim().toLowerCase().replace(/[^a-z0-9_-]+/g, "-").replace(/^-+|-+$/g, "");
        const type = state.sourceFormType || "web";
        const baseUrl = ($("#src-new-url")?.value || "").trim();
        const cmd = ($("#src-new-cmd")?.value || "").trim();
        if (!name) { showToast("Enter a source name"); return; }
        if (type === "command" && !cmd) { showToast("Enter a CLI command"); return; }
        if (type !== "command" && !baseUrl) { showToast("Enter a base URL"); return; }
        const entry = {
          Name: name,
          Enabled: true,
          Custom: true,
          Temporary: !!state.sourceFormTemporary,
          Type: type,
          BaseURL: baseUrl,
          Command: cmd,
          Referrer: ($("#src-new-ref")?.value || "").trim(),
          SearchPath: ($("#src-new-spath")?.value || "").trim(),
          SearchParam: ($("#src-new-sparam")?.value || "").trim(),
          TokenEnv: ($("#src-new-tok")?.value || "").trim(),
          Healthy: true,
        };
        const updated = [entry, ...list.filter((x) => x.Name !== name)];
        const lifeLabel = entry.Temporary ? " (temporary)" : " (saved)";
        state.showAddSource = false;
        state.sourceFormTemporary = false;
        state.sourceProbeRes = null;
        saveSourcesState({ ...st, Sources: updated }, `Added custom source "${name}"${lifeLabel}`);
      };
    }

    panel.querySelectorAll("[data-src-toggle]").forEach((cb) => {
      cb.onchange = () => {
        const idx = Number(cb.dataset.srcToggle);
        const updated = list.map((x, i) => (i === idx ? { ...x, Enabled: cb.checked } : x));
        saveSourcesState({ ...st, Sources: updated }, `${list[idx].Name}: ${cb.checked ? "Enabled" : "Disabled"}`);
      };
    });

    panel.querySelectorAll("[data-src-up]").forEach((btn) => {
      btn.onclick = () => {
        const idx = Number(btn.dataset.srcUp);
        if (idx <= 0) return;
        const updated = list.slice();
        [updated[idx - 1], updated[idx]] = [updated[idx], updated[idx - 1]];
        saveSourcesState({ ...st, OrderMode: "manual", Sources: updated }, `Moved ${updated[idx - 1].Name} up`);
      };
    });

    panel.querySelectorAll("[data-src-down]").forEach((btn) => {
      btn.onclick = () => {
        const idx = Number(btn.dataset.srcDown);
        if (idx >= list.length - 1) return;
        const updated = list.slice();
        [updated[idx + 1], updated[idx]] = [updated[idx], updated[idx + 1]];
        saveSourcesState({ ...st, OrderMode: "manual", Sources: updated }, `Moved ${updated[idx + 1].Name} down`);
      };
    });

    panel.querySelectorAll("[data-src-del]").forEach((btn) => {
      btn.onclick = () => {
        const idx = Number(btn.dataset.srcDel);
        const target = list[idx];
        const updated = list.filter((_, i) => i !== idx);
        saveSourcesState({ ...st, Sources: updated }, `Removed custom source "${target.Name}"`);
      };
    });
  }

  function otaBannerKey(o) {
    if (!o) return "";
    if (o.apkUpdateAvailable && o.apkLatestVersion) return `apk:${o.apkLatestVersion}`;
    if (o.updateAvailable && o.latestCommit) return `ui:${o.latestCommit}`;
    return "";
  }

  function formatBytesShort(bytes) {
    const n = Number(bytes || 0);
    if (!n || n <= 0) return "";
    if (n >= 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`;
    if (n >= 1024) return `${Math.round(n / 1024)} KB`;
    return `${n} B`;
  }

  function dismissUpdatePopup() {
    const modal = $("#update-popup-modal");
    if (modal) modal.hidden = true;
    const key = otaBannerKey(state.ota);
    if (key) {
      try { localStorage.setItem("kaidy-ota-popup-dismissed", key); } catch {}
    }
  }

  function maybeShowUpdatePopup() {
    const modal = $("#update-popup-modal");
    if (!modal || state.view === "watch" || state.otaBusy || state.apkBusy) return;
    const o = state.ota;
    const hasAPK = !!(o && o.apkSupported && o.apkUpdateAvailable && o.apkLatestVersion);
    const hasUI = !!(o && o.updateAvailable && o.latestCommit);
    if (!hasAPK && !hasUI) {
      modal.hidden = true;
      return;
    }
    const key = otaBannerKey(o);
    let dismissedBanner = "";
    let dismissedPopup = "";
    try {
      dismissedBanner = localStorage.getItem("kaidy-ota-dismissed") || "";
      dismissedPopup = localStorage.getItem("kaidy-ota-popup-dismissed") || "";
    } catch {}
    if (key && (dismissedBanner === key || dismissedPopup === key)) return;

    const badgeEl = $("#update-popup-badge");
    const titleEl = $("#update-popup-title");
    const descEl = $("#update-popup-desc");
    const applyBtn = $("#update-popup-apply");
    if (hasAPK) {
      const sizeStr = o.apkSizeBytes ? ` (${formatBytesShort(o.apkSizeBytes)})` : "";
      if (badgeEl) badgeEl.textContent = "APP UPDATE";
      if (titleEl) titleEl.textContent = `Kaidy v${o.apkLatestVersion} Available`;
      if (descEl) descEl.textContent = `A new signed Android APK update${sizeStr} is ready to download and install in-place without uninstalling.`;
      if (applyBtn) {
        applyBtn.disabled = false;
        applyBtn.textContent = `⬇ Install v${o.apkLatestVersion}`;
      }
    } else {
      if (badgeEl) badgeEl.textContent = "INSTANT UI UPDATE";
      if (titleEl) titleEl.textContent = `New UI Update (${o.latestShort || "latest"})`;
      if (descEl) descEl.textContent = o.latestMessage
        ? `${o.latestMessage} — applies in seconds without downloading an APK.`
        : "A newer Kaidy UI build is ready and applies instantly without an APK.";
      if (applyBtn) {
        applyBtn.disabled = false;
        applyBtn.textContent = "⚡ Update UI Now";
      }
    }
    modal.hidden = false;
  }

  function silentCheckForUpdates(force = false) {
    if (state.otaCheckInFlight || state.otaBusy || state.apkBusy) return;
    const now = Date.now();
    if (!force && state.otaLastCheckAt && (now - state.otaLastCheckAt) < 45000) return;
    state.otaCheckInFlight = true;
    state.otaLastCheckAt = now;
    api("/api/ota/status?check=1").then((res) => {
      if (res && res.ota) {
        state.ota = res.ota;
        renderUpdateBanner();
        maybeShowUpdatePopup();
        if (state.view === "settings") renderUpdatesPanel();
      }
    }).catch(() => {}).finally(() => {
      state.otaCheckInFlight = false;
    });
  }

  function renderUpdateBanner() {
    const banner = $("#update-banner");
    const msgEl = $("#update-banner-msg");
    const bannerBtn = $("#update-banner-apply");
    const o = state.ota;
    const hasAPK = !!(o && o.apkSupported && o.apkUpdateAvailable && o.apkLatestVersion);
    const hasUI = !!(o && o.updateAvailable && o.latestCommit);
    const hasUpdate = hasAPK || hasUI;

    document.querySelectorAll('.nav-pill[data-view="settings"], .dock-btn[data-view="settings"]').forEach((el) => {
      el.classList.toggle("has-update", hasUpdate);
    });

    if (!banner || !msgEl) return;
    const key = otaBannerKey(o);
    let dismissedKey = "";
    try { dismissedKey = localStorage.getItem("kaidy-ota-dismissed") || ""; } catch {}
    if (!hasUpdate || (key && dismissedKey === key)) {
      banner.hidden = true;
      return;
    }
    if (hasAPK) {
      const sizeStr = o.apkSizeBytes ? ` · ${formatBytesShort(o.apkSizeBytes)}` : "";
      msgEl.textContent = `New App Update v${o.apkLatestVersion} available (Core engine + UI${sizeStr})`;
      if (bannerBtn && !state.apkBusy) {
        bannerBtn.disabled = false;
        bannerBtn.textContent = `⬇ Install v${o.apkLatestVersion}`;
      }
    } else {
      const shortMsg = o.latestMessage ? ` — ${o.latestMessage}` : "";
      msgEl.textContent = `New UI Hot Update available (${o.latestShort})${shortMsg}`;
      if (bannerBtn && !state.otaBusy) {
        bannerBtn.disabled = false;
        bannerBtn.textContent = "⚡ Update Now";
      }
    }
    banner.hidden = false;
  }

  function reloadFreshUI(tag) {
    const u = new URL(window.location.href);
    u.searchParams.set("ota", String(tag || Date.now()));
    window.location.replace(u.toString());
  }

  async function applyHotUpdateNow() {
    if (state.otaBusy || state.apkBusy) return;
    state.otaBusy = true;
    renderUpdatesPanel();
    const bannerBtn = $("#update-banner-apply");
    if (bannerBtn) {
      bannerBtn.disabled = true;
      bannerBtn.textContent = "Updating…";
    }
    showToast("Downloading UI hot update…");
    try {
      const res = await api("/api/ota/apply", { method: "POST" });
      if (res && res.ota) state.ota = res.ota;
      try { localStorage.removeItem("kaidy-ota-dismissed"); } catch {}
      showToast((res && res.notice) || "UI hot update applied — reloading…");
      const tag = (res && res.ota && res.ota.currentShort) || Date.now();
      try { localStorage.removeItem("kaidy-ota-popup-dismissed"); } catch {}
      setTimeout(() => { reloadFreshUI(tag); }, 650);
    } catch (err) {
      showToast(`Hot update failed: ${err.message}`);
      state.otaBusy = false;
      renderUpdateBanner();
      renderUpdatesPanel();
    }
  }

  async function installAPKUpdateNow() {
    if (state.apkBusy || state.otaBusy) return;
    state.apkBusy = true;
    state.apkProgress = { downloading: true, percent: 0, phase: "Checking latest APK…" };
    renderUpdatesPanel();
    const bannerBtn = $("#update-banner-apply");
    if (bannerBtn) {
      bannerBtn.disabled = true;
      bannerBtn.textContent = "Downloading…";
    }
    showToast("Downloading Kaidy APK update…");

    const pollTimer = setInterval(async () => {
      try {
        const pr = await api("/api/ota/apk/progress");
        if (pr && pr.progress) {
          state.apkProgress = pr.progress;
          if (bannerBtn && state.apkBusy) {
            const pct = pr.progress.percent > 0 ? ` ${pr.progress.percent}%` : "";
            bannerBtn.textContent = `Downloading${pct}…`;
          }
          renderUpdatesPanel();
        }
      } catch {}
    }, 320);

    try {
      const res = await api("/api/ota/apk/install", { method: "POST" });
      clearInterval(pollTimer);
      state.apkProgress = {
        downloading: false,
        percent: 100,
        phase: (res && res.notice) || "Opening Android installer…",
      };
      try { localStorage.removeItem("kaidy-ota-dismissed"); } catch {}
      showToast((res && res.notice) || "Opening Android installer…");
    } catch (err) {
      clearInterval(pollTimer);
      state.apkProgress = { downloading: false, percent: 0, phase: "", error: err.message };
      showToast(`APK update failed: ${err.message}`);
    } finally {
      state.apkBusy = false;
      renderUpdateBanner();
      renderUpdatesPanel();
    }
  }

  function renderUpdatesPanel() {
    const panel = $("#updates-panel");
    if (!panel) return;
    const o = state.ota || { appVersion: "", active: false, checked: false, updateAvailable: false };
    const busy = state.otaBusy || state.apkBusy;
    const dis = busy ? "disabled" : "";
    const statusBadge = o.active
      ? `<span class="status-badge ok">Hot Update · ${esc(o.currentShort || "active")}</span>`
      : `<span class="status-badge muted">Built-in UI${o.appVersion ? ` · v${esc(o.appVersion)}` : ""}</span>`;

    let detailLine = "Instantly pull the latest UI, animations, player controls, and theme fixes directly in-app without downloading or reinstalling an APK.";
    if (o.checked && o.latestShort) {
      detailLine = o.updateAvailable
        ? `UI update ready: <strong>${esc(o.latestShort)}</strong> — ${esc(o.latestMessage || "Latest UI improvements")}`
        : `You are on the latest UI build (<strong>${esc(o.latestShort)}</strong>${o.latestMessage ? ` — ${esc(o.latestMessage)}` : ""}).`;
    } else if (o.active && o.currentMessage) {
      detailLine = `Active hot update: <strong>${esc(o.currentShort)}</strong> — ${esc(o.currentMessage)}`;
    }

    let apkSectionHTML = "";
    if (o.apkSupported) {
      const apkBadge = o.apkUpdateAvailable && o.apkLatestVersion
        ? `<span class="status-badge ok">v${esc(o.apkLatestVersion)} Available</span>`
        : `<span class="status-badge muted">${o.appVersion ? `App v${esc(o.appVersion)}` : "Installed App"}${o.checked && o.apkLatestVersion ? " · Up to date" : ""}</span>`;
      const sizeTxt = o.apkSizeBytes ? ` (${formatBytesShort(o.apkSizeBytes)})` : "";
      let apkDetail = "Installs full core engine, DNS, provider, and Android updates in-place (when Hot Update alone isn't enough) — keeps all logins and history.";
      if (o.apkUpdateAvailable && o.apkLatestVersion) {
        apkDetail = `New core app update <strong>v${esc(o.apkLatestVersion)}</strong>${sizeTxt} is ready — downloads inside Kaidy and updates in-place without uninstalling.`;
      } else if (o.checked && o.apkLatestVersion) {
        apkDetail = `Your Android app (<strong>v${esc(o.appVersion || o.apkLatestVersion)}</strong>) is up to date with the latest release.`;
      }
      const p = state.apkProgress;
      let progressHTML = "";
      if (state.apkBusy || (p && (p.percent > 0 || p.error))) {
        const pct = Math.max(0, Math.min(100, Number((p && p.percent) || 0)));
        const dlInfo = p && p.totalBytes > 0
          ? `${formatBytesShort(p.downloadedBytes)} / ${formatBytesShort(p.totalBytes)} (${pct}%)`
          : (pct > 0 ? `${pct}%` : "");
        const phaseTxt = (p && p.error) ? `Error: ${p.error}` : ((p && p.phase) || "Preparing download…");
        progressHTML = `
          <div class="apk-progress-wrap">
            <div class="apk-progress-meta">
              <span class="${p && p.error ? "err-text" : "muted small"}">${esc(phaseTxt)}</span>
              <span class="muted small">${esc(dlInfo)}</span>
            </div>
            ${!(p && p.error) ? `<div class="apk-progress-track"><div class="apk-progress-fill" style="width:${pct}%"></div></div>` : ""}
          </div>
        `;
      }
      const apkBtnLabel = state.apkBusy
        ? `Downloading${p && p.percent > 0 ? ` ${p.percent}%` : ""}…`
        : `⬇ Install App Update v${esc(o.apkLatestVersion)}`;
      const showApkBtn = !!(state.apkBusy || (o.apkUpdateAvailable && o.apkLatestVersion));
      const apkErrHTML = o.apkError ? `<p class="err-text" style="margin-top:0.5rem">App update check error: ${esc(o.apkError)}</p>` : "";

      apkSectionHTML = `
        <div class="updates-divider"></div>
        <div class="tracker-head">
          <div>
            <h3>Core App Update (In-App APK)</h3>
            <p class="muted small">${apkDetail}</p>
          </div>
          <div class="tracker-head-actions">
            ${apkBadge}
          </div>
        </div>
        ${apkErrHTML}
        ${progressHTML}
        <div class="tracker-acct-actions" style="margin-top:0.7rem">
          <button class="tb-btn" id="apk-check-btn" type="button" ${dis}>${busy ? "Checking…" : "↻ Check for App Update"}</button>
          ${showApkBtn ? `<button class="tb-btn accent" id="apk-install-btn" type="button" ${dis}>${apkBtnLabel}</button>` : ""}
        </div>
      `;
    }

    const showHotUpdateBtn = !!o.updateAvailable;
    const otaErrHTML = o.otaError ? `<p class="err-text" style="margin-top:0.5rem">UI update check error: ${esc(o.otaError)}</p>` : "";

    panel.innerHTML = `
      <div class="tracker-head">
        <div>
          <h2>App Updates (UI Hot Update${o.apkSupported ? " + APK" : ""})</h2>
          <p class="muted small">${detailLine}</p>
        </div>
        <div class="tracker-head-actions">
          ${statusBadge}
        </div>
      </div>
      ${otaErrHTML}
      <div class="tracker-acct-actions" style="margin-top:0.75rem">
        <button class="tb-btn" id="ota-check-btn" type="button" ${dis}>${busy ? "Checking…" : "↻ Check for UI Update"}</button>
        ${showHotUpdateBtn ? `<button class="tb-btn ${o.apkUpdateAvailable ? "" : "accent"}" id="ota-apply-btn" type="button" ${dis}>⚡ ${state.otaBusy ? "Updating UI…" : "Install UI Hot Update"}</button>` : ""}
        ${o.active ? `<button class="tb-btn danger-outline" id="ota-reset-btn" type="button" ${dis}>↺ Reset to Built-in</button>` : ""}
      </div>
      ${apkSectionHTML}
      ${state.isAndroid && !o.apkSupported ? `<p class="muted small" style="margin-top:0.65rem">For core engine/provider updates, APKs from Releases (v1.3.0+) use a permanent signing key and install right over your existing app without uninstalling.</p>` : ""}
    `;

    const runUpdateCheck = async (focusMode) => {
      state.otaBusy = true;
      renderUpdatesPanel();
      try {
        const res = await api("/api/ota/status?check=1");
        if (res && res.ota) state.ota = res.ota;
        renderUpdateBanner();
        if (focusMode === "apk") {
          if (state.ota && state.ota.apkError) {
            showToast(`App check failed: ${state.ota.apkError}`);
          } else if (state.ota && state.ota.apkUpdateAvailable) {
            showToast(`App APK update v${state.ota.apkLatestVersion} available`);
          } else {
            showToast(`App v${(state.ota && state.ota.appVersion) || ""} is up to date`);
          }
        } else if (state.ota && state.ota.apkSupported && state.ota.apkUpdateAvailable) {
          showToast(`App APK update v${state.ota.apkLatestVersion} available`);
        } else if (state.ota && state.ota.updateAvailable) {
          showToast(`UI hot update available (${state.ota.latestShort})`);
        } else {
          showToast("Already on latest app & UI build");
        }
      } catch (err) {
        showToast(`Update check failed: ${err.message}`);
      } finally {
        state.otaBusy = false;
        renderUpdatesPanel();
      }
    };

    const checkBtn = $("#ota-check-btn");
    if (checkBtn) {
      checkBtn.onclick = () => runUpdateCheck("ui");
    }

    const apkCheckBtn = $("#apk-check-btn");
    if (apkCheckBtn) {
      apkCheckBtn.onclick = () => runUpdateCheck("apk");
    }

    const applyBtn = $("#ota-apply-btn");
    if (applyBtn) {
      applyBtn.onclick = () => applyHotUpdateNow();
    }

    const apkBtn = $("#apk-install-btn");
    if (apkBtn) {
      apkBtn.onclick = () => installAPKUpdateNow();
    }

    const resetBtn = $("#ota-reset-btn");
    if (resetBtn) {
      resetBtn.onclick = async () => {
        state.otaBusy = true;
        renderUpdatesPanel();
        try {
          const res = await api("/api/ota/reset", { method: "POST" });
          if (res && res.ota) state.ota = res.ota;
          showToast((res && res.notice) || "Reverted to built-in UI — reloading…");
          setTimeout(() => { reloadFreshUI("reset-" + Date.now()); }, 650);
        } catch (err) {
          showToast(`Reset failed: ${err.message}`);
          state.otaBusy = false;
          renderUpdatesPanel();
        }
      };
    }
  }

  function buildSupportDiagnostics() {
    const enabledSources = ((state.sources && state.sources.Sources) || [])
      .filter((s) => s && s.Enabled)
      .map((s) => (s.Custom ? `${s.Name} (custom)` : s.Name));
    const lines = [
      "--- Kaidy Diagnostics (no tokens or passwords) ---",
      `App Version: ${state.appVersion ? "v" + state.appVersion : "unknown"}`,
      `Platform: ${state.isAndroid ? "Android APK" : "Desktop Web UI"}`,
    ];
    if (state.ota && state.ota.active && state.ota.currentShort) {
      lines.push(`UI Hot Update: ${state.ota.currentShort}`);
    }
    lines.push(`Theme: ${(state.settings && state.settings.Theme) || "kaidy"}`);
    lines.push(`Low-End Mode: ${state.lowEndMode ? "ON" : "OFF"}`);
    lines.push(`Enabled Sources: ${enabledSources.length ? enabledSources.join(", ") : "none"}`);
    return lines.join("\n");
  }

  function renderSupportPanel() {
    const panel = $("#support-panel");
    if (!panel) return;
    const email = (state.supportEmail || "").trim();
    const draft = state.supportDraft || { topic: "Bug Report", subject: "", message: "", includeDiag: true };

    if (!email) {
      panel.innerHTML = `
        <div class="shelf-head wrap" style="margin-bottom:0.35rem">
          <div>
            <h2>Support &amp; Feedback</h2>
            <p class="muted small">Found a bug or want to suggest a feature? Report it on GitHub Issues.</p>
          </div>
        </div>
        <div class="tracker-acct-actions" style="margin-top:0.6rem">
          <a class="tb-btn accent" href="https://github.com/v4vytsc-bit/kaidy/issues/new" target="_blank" rel="noopener noreferrer">↗ Open GitHub Support</a>
        </div>
      `;
      return;
    }

    const topics = ["Bug Report", "Stream / Source Issue", "Feature Request", "Account / Sync Help", "General Support"];
    panel.innerHTML = `
      <div class="shelf-head wrap" style="margin-bottom:0.25rem">
        <div>
          <h2>Support &amp; Contact Admin</h2>
          <p class="muted small">Send a support email directly from your mail app with optional app diagnostics attached.</p>
        </div>
      </div>
      <div class="support-form">
        <div class="support-row-2">
          <label class="support-field">
            <span class="tracker-label">Topic</span>
            <select class="tracker-input" id="support-topic">
              ${topics.map((t) => `<option value="${esc(t)}" ${t === draft.topic ? "selected" : ""}>${esc(t)}</option>`).join("")}
            </select>
          </label>
          <label class="support-field">
            <span class="tracker-label">Subject</span>
            <input class="tracker-input" id="support-subject" type="text" placeholder="Short summary (optional)" value="${esc(draft.subject || "")}" />
          </label>
        </div>
        <label class="support-field">
          <span class="tracker-label">Message</span>
          <textarea class="support-textarea" id="support-message" placeholder="Describe the issue or request...">${esc(draft.message || "")}</textarea>
        </label>
        <label class="support-diag-toggle">
          <input type="checkbox" id="support-diag" ${draft.includeDiag !== false ? "checked" : ""} />
          <span>Attach app version &amp; source diagnostics (no tokens or passwords)</span>
        </label>
        <div class="tracker-acct-actions" style="margin-top:0.2rem">
          <button class="tb-btn accent" id="support-mail-btn" type="button">✉ Mail Admin</button>
          <button class="tb-btn" id="support-copy-btn" type="button">📋 Copy Support Email</button>
        </div>
      </div>
    `;

    const topicEl = $("#support-topic");
    const subjEl = $("#support-subject");
    const msgEl = $("#support-message");
    const diagEl = $("#support-diag");
    if (topicEl) topicEl.onchange = () => { state.supportDraft.topic = topicEl.value; };
    if (subjEl) subjEl.oninput = () => { state.supportDraft.subject = subjEl.value; };
    if (msgEl) msgEl.oninput = () => { state.supportDraft.message = msgEl.value; };
    if (diagEl) diagEl.onchange = () => { state.supportDraft.includeDiag = !!diagEl.checked; };

    const mailBtn = $("#support-mail-btn");
    if (mailBtn) {
      mailBtn.onclick = () => {
        const topic = (topicEl && topicEl.value) || "Support";
        const rawSubj = ((subjEl && subjEl.value) || "").trim();
        const rawMsg = ((msgEl && msgEl.value) || "").trim();
        const includeDiag = !diagEl || diagEl.checked;
        const subject = `[Kaidy ${topic}] ${rawSubj || "Support Request"}`;
        const bodyParts = [];
        bodyParts.push(rawMsg || "Hi Admin,\n\nI need help with:");
        if (includeDiag) {
          bodyParts.push("");
          bodyParts.push(buildSupportDiagnostics());
        }
        const href = `mailto:${email}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(bodyParts.join("\n"))}`;
        const a = document.createElement("a");
        a.href = href;
        a.style.display = "none";
        document.body.appendChild(a);
        a.click();
        a.remove();
        showToast("Opening your mail app…");
      };
    }

    const copyBtn = $("#support-copy-btn");
    if (copyBtn) {
      copyBtn.onclick = async () => {
        try {
          if (navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(email);
            showToast(`Copied ${email}`);
            return;
          }
        } catch {}
        try {
          const ta = document.createElement("textarea");
          ta.value = email;
          ta.style.position = "fixed";
          ta.style.opacity = "0";
          document.body.appendChild(ta);
          ta.select();
          document.execCommand("copy");
          ta.remove();
          showToast(`Copied ${email}`);
        } catch {
          showToast(email);
        }
      };
    }
  }

  function renderSettings() {
    renderTrackerPanel();
    renderSourcesPanel();
    renderUpdatesPanel();
    renderSupportPanel();
    if (!state.ota) {
      api("/api/ota/status").then((res) => {
        if (res && res.ota) {
          state.ota = res.ota;
          renderUpdatesPanel();
        }
      }).catch(() => {});
    }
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
      { key: "DefaultMode", label: "Default Launch Mode", opts: ["tui", "web", "rofi", "classic"], desktopOnly: true },
      { key: "StreamQuality", label: "Stream Quality", opts: ["best", "1080p", "720p", "480p", "360p", "worst"] },
      { key: "SubOrDub", label: "Sub / Dub", opts: ["sub", "dub"] },
      { key: "Player", label: "External Video Player", opts: ["mpv", "vlc", "iina"], desktopOnly: true },
      { key: "AnimeNameLanguage", label: "Anime Title Language", opts: ["english", "romaji"] },
    ].filter((s) => !(state.isAndroid && s.desktopOnly));
    const toggles = [
      { key: "SkipOp", label: "Auto-Skip Openings (AniSkip)" },
      { key: "SkipEd", label: "Auto-Skip Endings (AniSkip)" },
      { key: "DisableDubSubtitles", label: "Disable Subtitles in Dub Mode" },
      { key: "DiscordPresence", label: "Discord Rich Presence", desktopOnly: true },
      { key: "HideMatureContent", label: "Hide 18+ / Mature Content" },
    ].filter((tg) => !(state.isAndroid && tg.desktopOnly));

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

    // Search Backend preference (Auto / AniList / MyAnimeList / Direct Sources)
    const backendRow = document.createElement("div");
    backendRow.className = "pref-row";
    const curBackend = state.searchBackend === "providers"
      ? "providers"
      : (state.settings.MetadataSource || "auto").toLowerCase();
    const backendOpts = [
      ["auto", "Auto (AniList / Tracker)"],
      ["anilist", "AniList"],
      ["myanimelist", "MyAnimeList"],
      ["providers", "Direct Sources"],
    ];
    backendRow.innerHTML = `<label>Search Backend</label><select>${backendOpts.map(([v, lbl]) => `<option value="${v}" ${v === curBackend ? "selected" : ""}>${lbl}</option>`).join("")}</select>`;
    backendRow.querySelector("select").onchange = (e) => {
      const val = e.target.value;
      const lbl = e.target.options[e.target.selectedIndex].text;
      if (val === "providers") {
        state.searchBackend = "providers";
        try { localStorage.setItem("kaidy-web-search-backend", "providers"); } catch {}
        saveSettings({ SearchBackend: "providers" }, `Search Backend → ${lbl}`);
      } else {
        state.searchBackend = val;
        try { localStorage.removeItem("kaidy-web-search-backend"); } catch {}
        saveSettings({ MetadataSource: val, SearchBackend: val }, `Search Backend → ${lbl}`);
      }
    };
    form.appendChild(backendRow);

    // Default Search Sort preference (persisted in kaidy.conf + localStorage)
    const sortRow = document.createElement("div");
    sortRow.className = "pref-row";
    const sortOpts = [
      ["relevance", "Best Match (Direct First)"],
      ["rating", "Top Rated"],
      ["year-desc", "Year: Newest"],
      ["year-asc", "Year: Oldest"],
      ["episodes", "Most Episodes"],
    ];
    sortRow.innerHTML = `<label>Default Search Sort</label><select>${sortOpts.map(([v, lbl]) => `<option value="${v}" ${v === state.searchSort ? "selected" : ""}>${lbl}</option>`).join("")}</select>`;
    sortRow.querySelector("select").onchange = (e) => {
      state.searchSort = e.target.value;
      try { localStorage.setItem("kaidy-web-search-sort", state.searchSort); } catch {}
      saveSettings({ SearchSort: state.searchSort }, `Default Search Sort → ${e.target.options[e.target.selectedIndex].text}`);
      if (state.view === "search") renderSearchView();
    };
    form.appendChild(sortRow);

    // Low-End Device Mode (persisted in kaidy.conf + localStorage)
    const lowEndRow = document.createElement("div");
    lowEndRow.className = "pref-row";
    lowEndRow.innerHTML = `<label>Low-End Device Mode (Lighter Animations)</label><input type="checkbox" ${state.lowEndMode ? "checked" : ""} />`;
    lowEndRow.querySelector("input").onchange = (e) => {
      applyLowEndMode(e.target.checked);
      saveSettings(
        { LowEndMode: e.target.checked },
        e.target.checked ? "Low-End Device Mode: ON (saved)" : "Rich Smooth Animations: ON (saved)"
      );
    };
    form.appendChild(lowEndRow);
  }

  function wirePullToRefresh() {
    const ptr = $("#ptr-indicator");
    const label = $("#ptr-label");
    if (!ptr || !label) return;
    let startY = 0;
    let startX = 0;
    let pulling = false;
    let pullDist = 0;
    let refreshing = false;
    const threshold = 68;

    const resetPtr = () => {
      pulling = false;
      pullDist = 0;
      ptr.classList.remove("visible", "ready", "refreshing");
      ptr.style.transform = "translate3d(-50%, -26px, 0) scale(0.92)";
    };

    window.addEventListener("touchstart", (e) => {
      if (refreshing || e.touches.length !== 1) return;
      if (state.view === "watch") return;
      const modal = $("#entry-modal");
      if (modal && !modal.hidden) return;
      if ((window.scrollY || document.documentElement.scrollTop || 0) > 2) return;
      startY = e.touches[0].clientY;
      startX = e.touches[0].clientX;
      pulling = true;
      pullDist = 0;
    }, { passive: true });

    window.addEventListener("touchmove", (e) => {
      if (!pulling || refreshing || e.touches.length !== 1) return;
      const dy = e.touches[0].clientY - startY;
      const dx = Math.abs(e.touches[0].clientX - startX);
      if (dy <= 0 || dx > dy * 0.75) {
        if (pullDist > 0) resetPtr();
        return;
      }
      if ((window.scrollY || document.documentElement.scrollTop || 0) > 2) {
        resetPtr();
        return;
      }
      pullDist = Math.min(115, dy * 0.55);
      if (pullDist > 12) {
        ptr.classList.add("visible");
        ptr.classList.toggle("ready", pullDist >= threshold);
        label.textContent = pullDist >= threshold ? "Release to refresh" : "Pull to refresh";
        ptr.style.transform = `translate3d(-50%, ${Math.round(-18 + pullDist * 0.65)}px, 0) scale(${pullDist >= threshold ? 1 : 0.95})`;
      }
    }, { passive: true });

    window.addEventListener("touchend", async () => {
      if (!pulling || refreshing) return;
      const shouldRefresh = pullDist >= threshold;
      pulling = false;
      if (!shouldRefresh) {
        resetPtr();
        return;
      }
      refreshing = true;
      ptr.classList.add("visible", "refreshing");
      ptr.classList.remove("ready");
      label.textContent = "Refreshing…";
      ptr.style.transform = "translate3d(-50%, 14px, 0) scale(1)";
      try {
        await refreshCurrentView(true);
      } finally {
        refreshing = false;
        setTimeout(resetPtr, 260);
      }
    }, { passive: true });
  }

  function wireEvents() {
    wirePullToRefresh();
    $("#brand-home").onclick = () => {
      const inp = $("#search-input");
      if (inp) inp.value = "";
      switchView("home");
      renderHome();
    };
    document.querySelectorAll(".nav-pill, .dock-btn").forEach((b) => { b.onclick = () => switchView(b.dataset.view); });
    document.querySelectorAll("[data-jump]").forEach((b) => { b.onclick = () => switchView(b.dataset.jump); });

    const homeRefreshBtn = $("#home-refresh-btn");
    if (homeRefreshBtn) {
      homeRefreshBtn.onclick = async () => {
        homeRefreshBtn.disabled = true;
        homeRefreshBtn.textContent = "↻ Refreshing…";
        try {
          await refreshCurrentView(true);
        } finally {
          homeRefreshBtn.disabled = false;
          homeRefreshBtn.textContent = "↻ Refresh";
        }
      };
    }

    $("#search-form").onsubmit = (e) => {
      e.preventDefault();
      runSearch($("#search-input").value);
    };

    const searchInputEl = $("#search-input");
    if (searchInputEl) {
      searchInputEl.addEventListener("keydown", (e) => {
        if (e.key === "Enter" || e.keyCode === 13) {
          e.preventDefault();
          runSearch(searchInputEl.value);
        }
      });
    }

    const searchBackBtn = $("#search-back-btn");
    if (searchBackBtn) {
      searchBackBtn.onclick = () => navigateBack();
    }
    const searchRefreshBtn = $("#search-refresh-btn");
    if (searchRefreshBtn) {
      searchRefreshBtn.onclick = async () => {
        if (!state.searchQuery) return;
        searchRefreshBtn.disabled = true;
        searchRefreshBtn.textContent = "↻ Refreshing…";
        try {
          await runSearch(state.searchQuery, { skipHistory: true, force: true });
        } finally {
          searchRefreshBtn.disabled = false;
          searchRefreshBtn.textContent = "↻ Refresh";
        }
      };
    }
    const searchSortSel = $("#search-sort-select");
    if (searchSortSel) {
      searchSortSel.onchange = (e) => {
        state.searchSort = e.target.value;
        try { localStorage.setItem("kaidy-web-search-sort", state.searchSort); } catch {}
        renderSearchView();
      };
    }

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

    $("#watch-back-btn").onclick = () => navigateBack();
    $("#ep-range-select").onchange = (e) => { state.watch.rangeIdx = Number(e.target.value); renderEpisodePanel(); };
    $("#ep-filter-input").oninput = () => renderEpisodePanel();
    $("#lib-filter-input").oninput = () => renderLibraryGrid();
    const libSyncBtn = $("#lib-sync-btn");
    if (libSyncBtn) {
      libSyncBtn.onclick = async () => {
        libSyncBtn.disabled = true;
        libSyncBtn.textContent = "Syncing…";
        try {
          const res = await api("/api/tracker/sync", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ action: "refresh" }),
          });
          if (res && res.result && res.result.status) state.tracker = res.result.status;
          await refreshAfterTrackerChange();
          showToast((res && res.notice) || "Library synced");
        } catch (err) {
          showToast(err.message || "Library sync failed");
        } finally {
          libSyncBtn.disabled = false;
          libSyncBtn.textContent = "↻ Sync";
        }
      };
    }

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
    const retryBtn = $("#player-retry-btn");
    if (retryBtn) {
      retryBtn.onclick = () => {
        if (state.watch.anime) loadEpisodeStream(state.watch.episode);
      };
    }
    const speedBtn = $("#speed-btn");
    if (speedBtn) {
      speedBtn.onclick = () => {
        const idx = SPEED_STEPS.indexOf(state.playbackRate);
        const next = SPEED_STEPS[(idx + 1) % SPEED_STEPS.length];
        applyPlaybackRate(next);
        showToast(`Speed: ${next}x`);
      };
    }

    // Double-tap left/right edges of the video stage to seek -10s / +10s
    const stage = $(".player-stage");
    let lastTapTime = 0;
    let lastTapSide = "";
    if (stage) {
      stage.addEventListener("touchend", (e) => {
        if (e.target.closest("button")) return;
        const touch = e.changedTouches && e.changedTouches[0];
        if (!touch) return;
        const rect = stage.getBoundingClientRect();
        const relX = (touch.clientX - rect.left) / Math.max(1, rect.width);
        const relY = (touch.clientY - rect.top) / Math.max(1, rect.height);
        // Ignore taps near bottom native video control bar
        if (relY > 0.78) return;
        const side = relX < 0.38 ? "left" : (relX > 0.62 ? "right" : "");
        if (!side) return;
        const now = Date.now();
        if (now - lastTapTime < 320 && lastTapSide === side) {
          lastTapTime = 0;
          lastTapSide = "";
          const vid = $("#video-player");
          if (vid && Number.isFinite(vid.duration) && vid.duration > 0) {
            const delta = side === "left" ? -10 : 10;
            vid.currentTime = Math.max(0, Math.min(vid.duration, (vid.currentTime || 0) + delta));
            showSeekBadge(delta);
          }
        } else {
          lastTapTime = now;
          lastTapSide = side;
        }
      }, { passive: true });
    }
    const ccBtn = $("#cc-btn");
    if (ccBtn) {
      ccBtn.onclick = () => {
        state.subtitlesEnabled = !state.subtitlesEnabled;
        syncSubtitleTracks($("#video-player"), state.watch.hls);
        showToast(state.subtitlesEnabled ? "Subtitles ON" : "Subtitles OFF");
      };
    }

    // Interactive 1:1 finger-tracking Spotlight carousel (touch + mouse drag) with live slide preview & progress rail
    const spotWrap = $("#spotlight-wrap");
    if (spotWrap) {
      let dragStartX = 0, dragStartY = 0, dragLastX = 0, dragStartTime = 0;
      let dragActive = false, dragLockedHoriz = false, dragLockedVert = false;

      const startDrag = (x, y) => {
        if (state.spotlight.length < 2 || state.spotlightAnimating) return;
        dragStartX = x;
        dragLastX = x;
        dragStartY = y;
        dragStartTime = performance.now();
        dragActive = true;
        dragLockedHoriz = false;
        dragLockedVert = false;
        clearInterval(state.spotlightTimer);
      };

      const moveDrag = (x, y, preventDefaultFn) => {
        if (!dragActive) return;
        const dx = x - dragStartX;
        const dy = y - dragStartY;
        if (!dragLockedHoriz && !dragLockedVert) {
          if (Math.abs(dx) > 8 && Math.abs(dx) > Math.abs(dy) * 1.1) {
            dragLockedHoriz = true;
            spotWrap.classList.add("dragging");
            const track = $("#spot-track");
            if (track) track.classList.remove("animating", "snapping");
          } else if (Math.abs(dy) > 10) {
            dragLockedVert = true;
            dragActive = false;
            resetSpotlightTimer();
            return;
          } else {
            return;
          }
        }
        if (preventDefaultFn) preventDefaultFn();
        dragLastX = x;
        const width = spotWrap.clientWidth || 360;
        const clampedDx = Math.max(-width * 0.96, Math.min(width * 0.96, dx));
        const progress = Math.min(1, Math.abs(clampedDx) / width);
        const track = $("#spot-track");
        const len = state.spotlight.length;
        const curIdx = state.spotlightIdx;
        const basePos = len > 1 ? curIdx + 1 : 0;
        if (track) {
          track.style.transform = `translate3d(calc(${-basePos * 100}% + ${clampedDx}px), 0, 0)`;
          const slides = track.querySelectorAll(".spot-slide");
          const nextPos = clampedDx < 0 ? basePos + 1 : basePos - 1;
          if (!state.lowEndMode) {
            slides.forEach((sl, sIdx) => {
              sl.classList.remove("slide-anim");
              if (sIdx === basePos) {
                sl.style.transform = `scale(${(1 - progress * 0.045).toFixed(4)})`;
                sl.style.opacity = `${(1 - progress * 0.35).toFixed(3)}`;
              } else if (sIdx === nextPos) {
                sl.style.transform = `scale(${(0.955 + progress * 0.045).toFixed(4)})`;
                sl.style.opacity = `${(0.6 + progress * 0.4).toFixed(3)}`;
              } else {
                sl.style.transform = "";
                sl.style.opacity = "";
              }
            });
          }
          const nextIdx = ((curIdx + (clampedDx < 0 ? 1 : -1)) % len + len) % len;
          spotWrap.querySelectorAll(".spot-dot").forEach((dot) => {
            const i = Number(dot.dataset.spot);
            if (i === curIdx) {
              dot.style.width = `${(40 - progress * 31).toFixed(1)}px`;
            } else if (i === nextIdx) {
              dot.style.width = `${(9 + progress * 31).toFixed(1)}px`;
            } else {
              dot.style.width = "";
            }
          });
        }
        const fill = $("#spot-drag-fill");
        if (fill) {
          fill.style.width = `${Math.round(progress * 100)}%`;
        }
      };

      const endDrag = () => {
        if (!dragActive) return;
        dragActive = false;
        const dx = dragLastX - dragStartX;
        const dt = Math.max(16, performance.now() - dragStartTime);
        const velocity = Math.abs(dx) / dt;
        const width = spotWrap.clientWidth || 360;
        spotWrap.classList.remove("dragging");
        const fill = $("#spot-drag-fill");
        if (fill) fill.style.width = "0%";

        if (!dragLockedHoriz) {
          return;
        }
        if (Math.abs(dx) > width * 0.18 || (Math.abs(dx) > 28 && velocity > 0.3)) {
          animateSpotlightStep(dx < 0 ? 1 : -1);
        } else {
          const track = $("#spot-track");
          const len = state.spotlight.length;
          const basePos = len > 1 ? state.spotlightIdx + 1 : 0;
          if (track) {
            track.classList.remove("animating");
            track.classList.add("snapping");
            track.style.transform = `translate3d(${-basePos * 100}%, 0, 0)`;
            track.querySelectorAll(".spot-slide").forEach((sl, sIdx) => {
              sl.classList.add("slide-anim");
              sl.style.transform = sIdx === basePos ? "scale(1)" : "scale(0.955)";
              sl.style.opacity = sIdx === basePos ? "1" : "0.6";
            });
          }
          spotWrap.querySelectorAll(".spot-dot").forEach((dot) => { dot.style.width = ""; });
        }
      };

      spotWrap.addEventListener("touchstart", (e) => {
        if (!e.touches || !e.touches.length || e.target.closest("button")) return;
        startDrag(e.touches[0].clientX, e.touches[0].clientY);
      }, { passive: true });
      spotWrap.addEventListener("touchmove", (e) => {
        if (!dragActive || !e.touches || !e.touches.length) return;
        moveDrag(e.touches[0].clientX, e.touches[0].clientY, () => e.preventDefault());
      }, { passive: false });
      spotWrap.addEventListener("touchend", endDrag, { passive: true });
      spotWrap.addEventListener("touchcancel", endDrag, { passive: true });

      spotWrap.addEventListener("pointerdown", (e) => {
        if (e.pointerType !== "mouse" || e.target.closest("button")) return;
        startDrag(e.clientX, e.clientY);
      });
      window.addEventListener("pointermove", (e) => {
        if (!dragActive || e.pointerType !== "mouse") return;
        moveDrag(e.clientX, e.clientY);
      });
      window.addEventListener("pointerup", (e) => {
        if (!dragActive || e.pointerType !== "mouse") return;
        endDrag();
      });
    }

    // Delegated tactile touch ripple across cards & interactive buttons
    document.addEventListener("pointerdown", (e) => {
      if (state.lowEndMode) return;
      const target = e.target.closest(".anime-card, .cta-btn, .tb-btn, .ep-tile, .dock-btn, .pill, .chip-btn, .spot-arrow");
      if (!target || target.disabled) return;
      const rect = target.getBoundingClientRect();
      if (rect.width < 10 || rect.height < 10) return;
      const size = Math.max(rect.width, rect.height) * 1.9;
      const ripple = document.createElement("span");
      ripple.className = "kaidy-ripple";
      ripple.style.width = `${size}px`;
      ripple.style.height = `${size}px`;
      ripple.style.left = `${e.clientX - rect.left}px`;
      ripple.style.top = `${e.clientY - rect.top}px`;
      target.appendChild(ripple);
      ripple.addEventListener("animationend", () => ripple.remove(), { once: true });
      setTimeout(() => ripple.remove(), 600);
    }, { passive: true });

    window.addEventListener("resize", () => requestAnimationFrame(syncNavIndicators), { passive: true });

    const bannerApply = $("#update-banner-apply");
    if (bannerApply) {
      bannerApply.onclick = () => {
        if (state.ota && state.ota.apkSupported && state.ota.apkUpdateAvailable) {
          installAPKUpdateNow();
        } else {
          applyHotUpdateNow();
        }
      };
    }
    const bannerDismiss = $("#update-banner-dismiss");
    if (bannerDismiss) {
      bannerDismiss.onclick = () => {
        const key = otaBannerKey(state.ota);
        if (key) {
          try {
            localStorage.setItem("kaidy-ota-dismissed", key);
            localStorage.setItem("kaidy-ota-popup-dismissed", key);
          } catch {}
        }
        const b = $("#update-banner");
        if (b) b.hidden = true;
        const m = $("#update-popup-modal");
        if (m) m.hidden = true;
      };
    }

    const updModal = $("#update-popup-modal");
    if (updModal) {
      updModal.onclick = (e) => { if (e.target === updModal) dismissUpdatePopup(); };
      const closeBtn = $("#update-popup-close");
      if (closeBtn) closeBtn.onclick = () => dismissUpdatePopup();
      const laterBtn = $("#update-popup-later");
      if (laterBtn) laterBtn.onclick = () => dismissUpdatePopup();
      const applyBtn = $("#update-popup-apply");
      if (applyBtn) {
        applyBtn.onclick = () => {
          updModal.hidden = true;
          if (state.ota && state.ota.apkSupported && state.ota.apkUpdateAvailable) {
            installAPKUpdateNow();
          } else {
            applyHotUpdateNow();
          }
        };
      }
    }

    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") silentCheckForUpdates(false);
    });
    window.addEventListener("focus", () => silentCheckForUpdates(false));
    setInterval(() => {
      if (document.visibilityState === "visible") silentCheckForUpdates(false);
    }, 10 * 60 * 1000);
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
    const editListBtn = $("#edit-list-btn");
    if (editListBtn) {
      editListBtn.onclick = () => {
        if (state.watch.anime) openEntryEditor(state.watch.anime);
      };
    }

    const entryModal = $("#entry-modal");
    if (entryModal) {
      entryModal.onclick = (e) => { if (e.target === entryModal) closeEntryEditor(); };
      $("#entry-modal-close").onclick = () => closeEntryEditor();
      $("#entry-modal-cancel").onclick = () => closeEntryEditor();
      $("#entry-modal-save").onclick = () => saveEntryEditor();
      document.querySelectorAll("[data-entry-status]").forEach((btn) => {
        btn.onclick = () => {
          const st = btn.dataset.entryStatus;
          setEntryModalStatus(st);
          const a = state.entryModal.anime;
          if (st === "COMPLETED" && a) {
            if (a.TotalEpisodes > 0) $("#entry-prog-input").value = String(a.TotalEpisodes);
            if (!$("#entry-end-date").value) $("#entry-end-date").value = todayISO();
          } else if (st === "CURRENT" && !$("#entry-start-date").value) {
            $("#entry-start-date").value = todayISO();
          }
        };
      });
      $("#entry-prog-dec").onclick = () => {
        const inp = $("#entry-prog-input");
        inp.value = String(Math.max(0, (parseInt(inp.value || "0", 10) || 0) - 1));
      };
      $("#entry-prog-inc").onclick = () => {
        const inp = $("#entry-prog-input");
        const max = state.entryModal.anime && state.entryModal.anime.TotalEpisodes > 0 ? state.entryModal.anime.TotalEpisodes : 99999;
        inp.value = String(Math.min(max, (parseInt(inp.value || "0", 10) || 0) + 1));
      };
      $("#entry-prog-max").onclick = () => {
        if (state.entryModal.anime && state.entryModal.anime.TotalEpisodes > 0) {
          $("#entry-prog-input").value = String(state.entryModal.anime.TotalEpisodes);
        }
      };
      $("#entry-rep-dec").onclick = () => {
        const inp = $("#entry-rep-input");
        inp.value = String(Math.max(0, (parseInt(inp.value || "0", 10) || 0) - 1));
      };
      $("#entry-rep-inc").onclick = () => {
        const inp = $("#entry-rep-input");
        inp.value = String((parseInt(inp.value || "0", 10) || 0) + 1);
      };
      $("#entry-score-slider").oninput = (e) => updateEntryScoreLabel(e.target.value);
      $("#entry-start-today").onclick = () => { $("#entry-start-date").value = todayISO(); };
      $("#entry-end-today").onclick = () => { $("#entry-end-date").value = todayISO(); };
    }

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
        refreshAfterTrackerChange();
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
    video.addEventListener("play", () => {
      if (state.view !== "watch") {
        video.pause();
        stopPlayer();
      }
    });
    const skipBtn = $("#skip-btn");
    let activeSkipEnd = 0;
    skipBtn.onclick = () => { if (activeSkipEnd > 0) video.currentTime = activeSkipEnd; skipBtn.hidden = true; };

    let lastPosSave = 0;
    video.onseeked = () => renderSubOverlay(video.currentTime || 0);
    document.addEventListener("fullscreenchange", () => syncSubtitleTracks(video, state.watch.hls));
    document.addEventListener("webkitfullscreenchange", () => syncSubtitleTracks(video, state.watch.hls));
    video.ontimeupdate = () => {
      const t = video.currentTime || 0;
      renderSubOverlay(t);
      const dur = video.duration || 0;
      const now = Date.now();
      if (dur > 30 && state.watch.anime) {
        if ((t / dur) >= 0.92) {
          clearSavedPosition(state.watch.anime, state.watch.episode);
        } else if (now - lastPosSave >= 3000) {
          lastPosSave = now;
          savePosition(state.watch.anime, state.watch.episode, t);
        }
      }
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

      const markPct = Math.min(0.98, Math.max(0.5, (Number(state.settings.PercentageToMarkComplete) || 85) / 100));
      const canTrack = state.watch.anime && (state.watch.anime.AnilistID > 0 || state.watch.anime.MalID > 0);
      if (!state.watch.markedCurrent && !state.privateMode && dur > 60 && (t / dur) >= markPct && canTrack) {
        state.watch.markedCurrent = true;
        api("/api/progress", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ anime: state.watch.anime, progress: state.watch.episode }),
        }).then(() => {
          state.watch.anime.Progress = Math.max(state.watch.anime.Progress || 0, state.watch.episode);
          renderEpisodePanel();
          showToast(`Auto-synced Ep ${state.watch.episode}`);
          refreshAfterTrackerChange();
        }).catch((err) => {
          if (err && err.message) showToast(`Sync failed: ${err.message}`);
        });
      }
    };

    video.onended = () => {
      if (state.watch.anime) clearSavedPosition(state.watch.anime, state.watch.episode);
      if ($("#opt-autonext").checked) {
        const eps = currentEpisodes();
        const idx = eps.findIndex((e) => e.Number === state.watch.episode);
        if (idx >= 0 && idx < eps.length - 1) loadEpisodeStream(eps[idx + 1].Number);
      }
    };

    // Auto-hide mobile bottom bar while watching or scrolling down when browsing;
    // smoothly reveal it again on upward scroll or near top.
    let lastScrollY = window.scrollY || 0;
    let scrollTicking = false;
    window.addEventListener("scroll", () => {
      if (scrollTicking) return;
      scrollTicking = true;
      requestAnimationFrame(() => {
        scrollTicking = false;
        const y = window.scrollY || 0;
        if (state.view === "watch") {
          setMobileDockHidden(true);
          lastScrollY = y;
          return;
        }
        const delta = y - lastScrollY;
        if (y <= 32) {
          setMobileDockHidden(false);
        } else if (delta >= 14 && y > 48) {
          setMobileDockHidden(true);
        } else if (delta <= -10) {
          setMobileDockHidden(false);
        }
        lastScrollY = y;
      });
    }, { passive: true });

    document.addEventListener("focusin", (e) => {
      const tag = e.target && e.target.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA") setMobileDockHidden(true);
    });
    document.addEventListener("focusout", () => {
      if (state.view !== "watch" && (window.scrollY || 0) <= 48) setMobileDockHidden(false);
    });
  }

  function renderHomeSkeletons() {
    $("#spotlight-wrap").innerHTML = `<div class="spotlight-skeleton"></div>`;
    $("#home-grid").innerHTML = Array.from({ length: 8 }, () => `<div class="skel-card"></div>`).join("");
  }

  async function init() {
    applyLowEndMode(state.lowEndMode);
    wireEvents();
    requestAnimationFrame(syncNavIndicators);
    try {
      const savedSpeed = Number(localStorage.getItem("kaidy-web-speed") || "1");
      applyPlaybackRate(savedSpeed);
    } catch {}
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

    // Check for UI/APK updates independently of /api/home so slow sources never delay update popups.
    setTimeout(() => silentCheckForUpdates(true), 1200);

    try {
      const [boot, home] = await Promise.all([api("/api/bootstrap"), api("/api/home")]);
      state.settings = boot.settings || {};
      state.tracker = boot.tracker || null;
      state.themes = boot.themes || [];
      if (boot.sources) state.sources = boot.sources;
      state.privateMode = !!boot.privateMode;
      state.isAndroid = !!boot.isAndroid;
      state.appVersion = boot.version || "";
      state.supportEmail = (boot.supportEmail || "").trim();
      document.documentElement.dataset.android = state.isAndroid ? "true" : "false";
      if (typeof state.settings.LowEndMode === "boolean") {
        applyLowEndMode(state.settings.LowEndMode);
      }
      if (state.settings.SearchSort) {
        state.searchSort = state.settings.SearchSort;
        try { localStorage.setItem("kaidy-web-search-sort", state.searchSort); } catch {}
      }
      if (state.settings.SearchBackend) {
        state.searchBackend = state.settings.SearchBackend;
        try {
          if (state.searchBackend === "providers") localStorage.setItem("kaidy-web-search-backend", "providers");
          else localStorage.removeItem("kaidy-web-search-backend");
        } catch {}
      }
      if (typeof state.settings.SkipSourceVerify === "boolean") {
        state.sourceSkipVerify = state.settings.SkipSourceVerify;
        try { localStorage.setItem("kaidy-web-skip-probe", state.sourceSkipVerify ? "1" : "0"); } catch {}
      }
      try {
        const curURL = new URL(window.location.href);
        if (curURL.searchParams.has("ota")) {
          curURL.searchParams.delete("ota");
          window.history.replaceState(null, "", curURL.pathname + curURL.search + curURL.hash);
        }
      } catch {}
      const verEl = $("#ver-pill");
      if (verEl) verEl.textContent = boot.version ? `v${boot.version}` : "";
      $("#private-pill").hidden = !state.privateMode;
      applyTheme(state.settings.Theme || "kaidy");

      state.homeSourceLabel = home.sourceLabel || "";
      state.customOnlyMode = typeof home.customOnlyMode === "boolean" ? home.customOnlyMode : isCustomOnlySources();
      state.spotlight = home.spotlight || [];
      state.trending = home.trending || [];
      state.continueWatching = state.customOnlyMode ? [] : (home.continueWatching || []);
      renderHome();
      resetSpotlightTimer();

      if (!state.privateMode && state.trending.length && !state.customOnlyMode) {
        try {
          localStorage.setItem("kaidy-web-home-v1", JSON.stringify({
            spotlight: state.spotlight,
            trending: state.trending,
            continueWatching: state.continueWatching,
          }));
        } catch {}
      }

      // Trigger a follow-up check after bootstrap completes if initial check hasn't resolved yet.
      setTimeout(() => silentCheckForUpdates(false), 2200);
    } catch (err) {
      showToast(`Bootstrap error: ${err.message}`);
    }
  }

  init();
})();
