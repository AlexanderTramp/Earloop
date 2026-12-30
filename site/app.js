// Earloop Website — Vibrant Interactive Motion & Sandbox Controller

// 1. Light Default / Night Indigo Dark Theme Switcher
const themeBtn = document.getElementById("theme-toggle");
const themePath = document.getElementById("theme-icon-path");
function applyTheme(theme) {
  document.documentElement.dataset.theme = theme;
  if (themePath) {
    themePath.setAttribute("d", theme === "dark"
      ? "M12 3v2m0 14v2m9-9h-2M5 12H3m15.36-6.36-1.41 1.41M7.05 16.95l-1.41 1.41m12.72 0-1.41-1.41M7.05 7.05 5.64 5.64M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z"
      : "M20 14.5A8 8 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z");
  }
}
const savedTheme = (() => { try { return localStorage.getItem("earloop-theme"); } catch { return null; } })();
applyTheme(savedTheme === "dark" ? "dark" : "light");
themeBtn?.addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
  applyTheme(next);
  try { localStorage.setItem("earloop-theme", next); } catch {}
});

// 2. Hero Playable Dual-Pane Workbench Sandbox
const sandboxData = [
  {
    time: "00:36", progress: 38,
    zh: "宇宙充满了神秘与奇观。",
    words: [
      { w: "Space", ipa: "/speɪs/", cefr: "A2", def: "n. 太空，宇宙；空间", key: true },
      { w: "is", ipa: "/ɪz/", cefr: "A1", def: "v. 是（be 动词）", key: false },
      { w: "full", ipa: "/fʊl/", cefr: "A2", def: "adj. 充满的（full of）", key: true },
      { w: "of", ipa: "/əv/", cefr: "A1", def: "prep. 属于；……的（弱读）", key: false },
      { w: "mystery", ipa: "/ˈmɪs.tər.i/", cefr: "B1", def: "n. 神秘事物，奥秘", key: true, due: true },
      { w: "and", ipa: "/ənd/", cefr: "A1", def: "conj. 和，以及", key: false },
      { w: "wonder.", ipa: "/ˈwʌn.dər/", cefr: "B1", def: "n. 奇观，惊叹", key: true }
    ]
  },
  {
    time: "00:39", progress: 56,
    zh: "那里有无数闪闪发光的星辰。",
    words: [
      { w: "There", ipa: "/ðeər/", cefr: "A1", def: "adv. 在那里", key: false },
      { w: "are", ipa: "/ɑːr/", cefr: "A1", def: "v. 有，存在", key: false },
      { w: "so", ipa: "/soʊ/", cefr: "A1", def: "adv. 如此，这么", key: false },
      { w: "many", ipa: "/ˈmen.i/", cefr: "A1", def: "det. 许多", key: false },
      { w: "sparkling", ipa: "/ˈspɑːr.klɪŋ/", cefr: "B2", def: "adj. 闪闪发光的；充满活力的", key: true, due: true },
      { w: "stars.", ipa: "/stɑːrz/", cefr: "A2", def: "n. 星星（复数）", key: true }
    ]
  },
  {
    time: "00:41", progress: 74,
    zh: "有时科学家称它为暗物质。",
    words: [
      { w: "Scientists", ipa: "/ˈsaɪ.ən.tɪsts/", cefr: "B1", def: "n. 科学家", key: true },
      { w: "call", ipa: "/kɔːl/", cefr: "A2", def: "v. 称作，叫作", key: false },
      { w: "it", ipa: "/ɪt/", cefr: "A1", def: "pron. 它", key: false },
      { w: "dark", ipa: "/dɑːrk/", cefr: "A2", def: "adj. 黑暗的", key: true },
      { w: "matter.", ipa: "/ˈmæt.ər/", cefr: "B2", def: "n. 物质；事情", key: true, due: true }
    ]
  },
  {
    time: "00:43", progress: 90,
    zh: "一种难以言喻的静谧之感。",
    words: [
      { w: "A", ipa: "/ə/", cefr: "A1", def: "art. 一个", key: false },
      { w: "quiet", ipa: "/ˈkwaɪ.ət/", cefr: "A2", def: "adj. 安静的，静谧的", key: true },
      { w: "feeling", ipa: "/ˈfiː.lɪŋ/", cefr: "A2", def: "n. 感觉，情绪", key: true },
      { w: "beyond", ipa: "/bɪˈjɑːnd/", cefr: "B2", def: "prep. 超出，难以（用语言表达）", key: true, due: true },
      { w: "words.", ipa: "/wɜːrdz/", cefr: "A1", def: "n. 词语，话语", key: true }
    ]
  }
];

let sbLine = 0;
let sbMode = "sub";
let sbPlaying = true;
let sbWordTick = 0;
let sbActiveWord = sandboxData[0].words[4];
const sbSaved = new Set(["mystery"]);
const sbKnown = new Set();

const enEl = document.getElementById("sb-en");
const zhEl = document.getElementById("sb-zh");
const listEl = document.getElementById("sb-list");
const popSaveBtn = document.getElementById("pop-save-btn");
const popKnowBtn = document.getElementById("pop-know-btn");
const savedStatusEl = document.getElementById("sb-saved-status");
const roundNumEl = document.getElementById("sb-round-num");
const timeEl = document.getElementById("sb-time");
const progEl = document.getElementById("sb-progress");

function cleanWord(w) {
  return w.replace(/[.,!?]/g, "");
}

function syncPopActions() {
  if (!sbActiveWord) return;
  const key = cleanWord(sbActiveWord.w);
  const isSaved = sbSaved.has(key);
  const isKnown = sbKnown.has(key);
  if (popSaveBtn) {
    popSaveBtn.textContent = isSaved ? "✓ 已在生词本" : "+ 加入生词本";
  }
  if (popKnowBtn) {
    popKnowBtn.hidden = isSaved;
    popKnowBtn.textContent = isKnown ? "✓ 已认识" : "认识";
  }
  if (savedStatusEl) {
    savedStatusEl.textContent = sbSaved.size > 0
      ? `生词本已收藏 ${sbSaved.size} 词 · 次日自动安排复习`
      : "点击字幕中的任意单词，查词并加入生词本";
  }
}

function showPop(item) {
  sbActiveWord = item;
  document.getElementById("pop-word").textContent = cleanWord(item.w);
  document.getElementById("pop-ipa").textContent = item.ipa;
  document.getElementById("pop-cefr").textContent = item.cefr;
  document.getElementById("pop-def").textContent = item.def;
  syncPopActions();
}

function renderSandbox() {
  const row = sandboxData[sbLine];
  const activeKey = sbActiveWord ? cleanWord(sbActiveWord.w) : "";
  enEl.innerHTML = "";
  row.words.forEach((item, idx) => {
    const clean = cleanWord(item.w);
    const btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = item.w;
    const blurred = sbMode === "blind" || (sbMode === "key" && !item.key);
    btn.className = "sb-word"
      + (clean === activeKey ? " selected" : "")
      + (sbSaved.has(clean) && clean !== activeKey ? " due" : "")
      + (sbPlaying && idx === sbWordTick && !blurred ? " speaking" : "")
      + (blurred ? " blurred" : "");
    btn.addEventListener("click", () => {
      showPop(item);
      renderSandbox();
    });
    enEl.appendChild(btn);
  });
  zhEl.textContent = sbMode === "blind" ? "（完全盲听 · 隐藏文字，专注听原声）" : row.zh;
  roundNumEl.textContent = String(sbLine + 1);
  timeEl.textContent = row.time;
  progEl.style.width = row.progress + "%";

  listEl.innerHTML = "";
  sandboxData.forEach((r, idx) => {
    const card = document.createElement("button");
    card.type = "button";
    card.className = "sb-item" + (idx === sbLine ? " active" : "");
    card.innerHTML = `<strong>${r.words.map(x => x.w).join(" ")}</strong><span>${r.time}</span>`;
    card.addEventListener("click", () => {
      sbLine = idx;
      sbWordTick = 0;
      const firstKey = r.words.find(x => x.due || x.key) || r.words[0];
      showPop(firstKey);
      renderSandbox();
    });
    listEl.appendChild(card);
  });
  syncPopActions();
}
showPop(sbActiveWord);
renderSandbox();

document.querySelectorAll(".sb-modes button").forEach(btn => {
  btn.addEventListener("click", () => {
    sbMode = btn.dataset.mode;
    document.querySelectorAll(".sb-modes button").forEach(b => b.setAttribute("aria-pressed", String(b === btn)));
    renderSandbox();
  });
});

document.getElementById("sb-play")?.addEventListener("click", () => {
  sbPlaying = !sbPlaying;
  document.getElementById("sb-play-icon").innerHTML = sbPlaying
    ? '<path d="M7 5h3.5v14H7zM13.5 5H17v14h-3.5z"/>'
    : '<path d="M8.6 5.4C7.3 4.6 6 5.5 6 7v10c0 1.5 1.3 2.4 2.6 1.6l8.6-5c1.2-.7 1.2-2.5 0-3.2l-8.6-5z"/>';
  renderSandbox();
});

popSaveBtn?.addEventListener("click", () => {
  if (!sbActiveWord) return;
  const key = cleanWord(sbActiveWord.w);
  if (sbSaved.has(key)) sbSaved.delete(key);
  else {
    sbSaved.add(key);
    sbKnown.delete(key);
  }
  renderSandbox();
});

popKnowBtn?.addEventListener("click", () => {
  if (!sbActiveWord) return;
  const key = cleanWord(sbActiveWord.w);
  if (sbKnown.has(key)) sbKnown.delete(key);
  else {
    sbKnown.add(key);
    sbSaved.delete(key);
  }
  renderSandbox();
});

setInterval(() => {
  if (sbPlaying) {
    sbWordTick = (sbWordTick + 1) % sandboxData[sbLine].words.length;
    renderSandbox();
  }
}, 720);

// 3. 3D Parallax on Hero Sandbox & Planet
const sandboxWrap = document.querySelector(".sandbox-wrap");
const sandboxEl = document.getElementById("hero-sandbox");
const planetEl = document.getElementById("deco-planet");
sandboxWrap?.addEventListener("mousemove", (e) => {
  const r = sandboxWrap.getBoundingClientRect();
  const nx = (e.clientX - r.left) / r.width - 0.5;
  const ny = (e.clientY - r.top) / r.height - 0.5;
  sandboxEl.style.transform = `perspective(1200px) rotateY(${nx * 4.5}deg) rotateX(${-ny * 3.5}deg)`;
  if (planetEl) planetEl.style.transform = `translate(${-nx * 18}px, ${-ny * 14}px)`;
});
sandboxWrap?.addEventListener("mouseleave", () => {
  sandboxEl.style.transform = "";
  if (planetEl) planetEl.style.transform = "";
});

// 4. Live Canvas Waveform inside Hero Video
const waveCanvas = document.getElementById("hero-wave");
if (waveCanvas) {
  const ctx = waveCanvas.getContext("2d");
  let phase = 0;
  let waveSpeed = 1;
  window.__setWaveSpeed = (s) => { waveSpeed = s; };
  function drawWave() {
    const w = waveCanvas.width = waveCanvas.offsetWidth * 2;
    const h = waveCanvas.height = waveCanvas.offsetHeight * 2;
    ctx.clearRect(0, 0, w, h);
    phase += (sbPlaying ? 0.08 : 0.015) * waveSpeed;
    const bars = 48;
    const gap = 8;
    const bw = (w - gap * bars) / bars;
    for (let i = 0; i < bars; i++) {
      const env = Math.sin((i / bars) * Math.PI);
      const val = (Math.sin(i * 0.45 + phase * 2) * 0.4 + Math.cos(i * 0.85 - phase * 1.4) * 0.35 + 0.5) * env;
      const bh = Math.max(8, val * h * 0.86);
      const x = i * (bw + gap);
      const y = (h - bh) / 2;
      const g = ctx.createLinearGradient(0, y, 0, y + bh);
      g.addColorStop(0, "#ff8e42");
      g.addColorStop(1, "#e8346d");
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.roundRect(x, y, bw, bh, 99);
      ctx.fill();
    }
    requestAnimationFrame(drawWave);
  }
  drawWave();
}

// 5. Interactive Dictation Mini-Game + Z/X Keycaps
const dictWords = ["Practice", "makes", "every", "phrase", "click."];
let dictCount = 2;
const dictSlots = document.getElementById("dict-slots");
const dictBar = document.getElementById("dict-bar");
const dictStatus = document.getElementById("dict-status");
function renderDict() {
  dictSlots.innerHTML = "";
  dictWords.forEach((w, i) => {
    const s = document.createElement("div");
    s.className = "word-slot" + (i < dictCount ? " filled" : "");
    s.textContent = i < dictCount ? w : "_____";
    dictSlots.appendChild(s);
  });
  dictBar.style.width = `${(dictCount / dictWords.length) * 100}%`;
  dictStatus.textContent = dictCount === dictWords.length
    ? "✓ PERFECT! +50 XP"
    : `ROUND ${dictCount} / ${dictWords.length}`;
}
renderDict();
document.getElementById("dict-fill-btn")?.addEventListener("click", () => {
  dictCount = dictCount < dictWords.length ? dictCount + 1 : 1;
  renderDict();
});
document.getElementById("dict-reset-btn")?.addEventListener("click", () => {
  dictCount = 0;
  renderDict();
});

const keyFb = document.getElementById("key-feedback");
const pianoHints = {
  escape: "Esc · 关闭展开的浮层或返回上一页",
  q: "Q · 打开练习方式菜单（带字幕 / 关键词盲听 / 完全盲听 · 选词 / 填空 / 整句）",
  w: "W · 打开倍速菜单，调节播放速度",
  e: "E · 打开难点菜单，查看或标记素材难度",
  r: "R · 口语跟读：开始 / 停止录音",
  t: "T · 口语跟读：回放自己的录音（紧挨 R 键）",
  y: "Y · 继续转写尚未完成的字幕",
  a: "A · 句内微退 1.5 秒，立即重听连读处",
  s: "S · 0.75× 慢速回听 1.5 秒，到点自动恢复原速",
  d: "D · 切换单句循环，反复磨当前句",
  f: "F（定位键）· 从句首重听本句",
  g: "G · 设定或取消 AB 区间循环",
  z: "Z · 盲听模式下临时查看 / 隐藏原句",
  x: "X · 原文 ↔ 双语一键切换，瞄一眼中文再收回",
  c: "C · 一键显示 / 隐藏字幕",
  v: "V · 打开字幕显示与翻译菜单",
  " ": "Space · 播放 / 暂停（大拇指踏板）",
  arrowleft: "← · 跳回上一句并立即播放",
  arrowright: "→ · 跳到下一句并立即播放",
};
let slowReplayTimer = null;
function triggerPianoKey(k) {
  const btn = document.querySelector(`.kb60-key[data-key="${CSS.escape(k)}"]`);
  if (!btn || !keyFb) return;
  btn.classList.add("pressed");
  setTimeout(() => btn.classList.remove("pressed"), 140);
  keyFb.textContent = pianoHints[k] || "";
  if (k === "a") {
    sbWordTick = Math.max(0, sbWordTick - 2);
  } else if (k === "s") {
    clearTimeout(slowReplayTimer);
    window.__setWaveSpeed?.(0.5);
    slowReplayTimer = setTimeout(() => {
      window.__setWaveSpeed?.(1);
      keyFb.textContent = "S · 已自动恢复 1.0× 原速播放";
    }, 1500);
  }
}
document.querySelectorAll(".kb60-key[data-key]").forEach((btn) => {
  btn.addEventListener("click", () => triggerPianoKey(btn.dataset.key));
});
document.addEventListener("keydown", (e) => {
  if (e.metaKey || e.ctrlKey || e.altKey || e.repeat) return;
  const tag = document.activeElement?.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || document.activeElement?.isContentEditable) return;
  const k = e.key === " " ? " " : e.key.toLowerCase();
  if (!pianoHints[k]) return;
  if (k === " " && !document.activeElement?.closest(".kb60-chassis")) return;
  triggerPianoKey(k);
});

// 6. Interactive SRS Day Nodes + 3D Flip Card
const dayBtns = document.querySelectorAll(".day-node");
const srsBar = document.getElementById("srs-bar");
dayBtns.forEach((b, i) => {
  b.addEventListener("click", () => {
    dayBtns.forEach(x => x.classList.remove("active"));
    b.classList.add("active");
    srsBar.style.width = `${((i + 1) / dayBtns.length) * 100}%`;
  });
});
const flipCard = document.getElementById("flip-card");
flipCard?.addEventListener("click", () => flipCard.classList.toggle("flipped"));
flipCard?.addEventListener("keydown", (e) => {
  if (e.key === "Enter" || e.key === " ") {
    e.preventDefault();
    flipCard.classList.toggle("flipped");
  }
});

// 7. Scroll Reveal Animation
const io = new IntersectionObserver((entries) => {
  entries.forEach(en => {
    if (en.isIntersecting) {
      en.target.classList.add("in");
      io.unobserve(en.target);
    }
  });
}, { threshold: 0.14 });
document.querySelectorAll(".reveal").forEach(el => io.observe(el));

// 8. Auto-sync Latest Stable Release (R2 latest.json first, GitHub API fallback)
async function syncRelease() {
  const repo = "AlexanderTramp/Earloop";
  const normalizeBase = (raw) => {
    if (typeof raw !== "string") return "";
    let base = raw.trim().replace(/\/+$/, "");
    if (!base) return "";
    if (!/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(base) && /^[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}(\/|$)/.test(base)) {
      base = "https://" + base;
    }
    return base.startsWith("https://") ? base : "";
  };
  const applyRelease = (tag, downloadBase) => {
    if (!/^v\d+\.\d+\.\d+$/.test(tag)) return;
    const ver = tag.slice(1);
    const label = document.querySelector("[data-version]");
    if (label) label.textContent = "v" + ver;
    const base = normalizeBase(downloadBase) || `https://github.com/${repo}/releases/download/${tag}`;
    document.querySelectorAll("[data-installer]").forEach(a => {
      a.textContent = a.textContent.replace(/v\d+\.\d+\.\d+/, tag);
      a.href = `${base}/Earloop-${ver}-${a.dataset.installer}`;
    });
  };
  try {
    const r2 = await fetch("https://assets.alexgilfoyle.uk/latest.json");
    if (r2.ok) {
      const meta = await r2.json();
      if (meta && typeof meta.tag === "string") {
        applyRelease(meta.tag, meta.downloadBase);
        return;
      }
    }
  } catch {}
  const res = await fetch(`https://api.github.com/repos/${repo}/releases/latest`);
  if (!res.ok) return;
  const rel = await res.json();
  if (rel.draft || rel.prerelease) return;
  applyRelease(rel.tag_name, "");
}
syncRelease().catch(() => {});

// 9. QQ Group QR Dialog
function initQQDialog() {
  const dialog = document.getElementById("qq-dialog");
  if (!dialog) return;
  document.querySelectorAll("[data-qq-open]").forEach(btn => {
    btn.addEventListener("click", () => dialog.showModal());
  });
  dialog.querySelector("[data-qq-close]")?.addEventListener("click", () => dialog.close());
  const copyBtn = dialog.querySelector("[data-qq-copy]");
  copyBtn?.addEventListener("click", async () => {
    const num = copyBtn.dataset.qqCopy || "";
    try {
      await navigator.clipboard.writeText(num);
      copyBtn.textContent = "已复制";
      setTimeout(() => { copyBtn.textContent = "复制群号"; }, 1800);
    } catch {
      copyBtn.textContent = num;
    }
  });
  dialog.addEventListener("click", (e) => {
    if (e.target === dialog) dialog.close();
  });
}
initQQDialog();

// 10. Live Recommended Shows Catalog (synced from recommend.json)
async function initDiscoverCatalog() {
  const grid = document.getElementById("discover-grid");
  const countEl = document.getElementById("discover-count");
  const moreWrap = document.getElementById("discover-more-wrap");
  const toggleBtn = document.getElementById("discover-toggle-btn");
  const pauseBtn = document.getElementById("discover-pause-btn");
  if (!grid) return;

  const groupLabels = { news: "实时新闻", podcast: "实时播客", learning: "学习类" };
  let allShows = [];
  let region = "all";
  let group = "all";
  let expanded = false;
  let paused = false;

  const urls = [
    "https://assets.alexgilfoyle.uk/recommend.json",
    "./recommend.json",
    "https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/internal/desktop/recommend.json",
    "https://gh-proxy.com/https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/internal/desktop/recommend.json",
    "https://ghproxy.net/https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/internal/desktop/recommend.json"
  ];
  for (const url of urls) {
    try {
      const res = await fetch(url);
      if (!res.ok) continue;
      const data = await res.json();
      if (Array.isArray(data) && data.length > 0) {
        allShows = data.filter(x => x && typeof x.name === "string" && typeof x.link === "string" && x.link.startsWith("https://"));
        break;
      }
    } catch {}
  }
  if (allShows.length === 0) return;

  function sourceLabel(item) {
    try {
      const h = new URL(item.link).hostname.replace(/^www\./, "");
      if (h.includes("youtube.com")) return "YouTube";
      if (h.includes("bilibili.com")) return "B站";
      if (h.includes("xiaoyuzhoufm.com")) return "小宇宙";
      if (h.includes("ximalaya.com")) return "喜马拉雅";
      if (h.includes("bbci.co.uk")) return "BBC";
      if (h.includes("npr.org")) return "NPR";
      if (h.includes("acast.com")) return "Acast 播客";
      if (h.includes("cgtn.com") || h.includes("meldingcloud.com")) return "CGTN Radio";
      return "播客 RSS";
    } catch {
      return "播客";
    }
  }

  function escapeHTML(str) {
    return String(str ?? "").replace(/[&<>"']/g, ch => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
  }

  function cardHTML(s, clone) {
    const cover = typeof s.cover === "string" && s.cover.startsWith("https://") ? escapeHTML(s.cover) : "assets/icon.svg";
    const grpKey = s.group === "news" || s.group === "podcast" || s.group === "learning" ? s.group : "podcast";
    const grp = groupLabels[s.group] || "推荐";
    const reg = s.region === "china" ? "国内" : "海外";
    const cloneAttrs = clone ? ` aria-hidden="true" tabindex="-1"` : "";
    return `<a class="show-card" data-cat="${grpKey}" href="${escapeHTML(s.link)}" target="_blank" rel="noopener noreferrer"${cloneAttrs}>
      <div class="show-card-head">
        <div class="show-cover-wrap">
          <img class="show-cover" src="${cover}" alt="" width="46" height="46" loading="lazy" decoding="async" referrerpolicy="no-referrer">
        </div>
        <div class="show-head-meta">
          <span class="show-source">${escapeHTML(sourceLabel(s))}</span>
          ${s.cefr ? `<span class="show-cefr">${escapeHTML(s.cefr)}</span>` : ""}
        </div>
      </div>
      <h3>${escapeHTML(s.name)}</h3>
      <p>${escapeHTML(s.about || s.listeningTip || "")}</p>
      <div class="show-meta">
        <span>${reg} · ${grp}</span>
        <span class="show-link-hint">查看源 ↗</span>
      </div>
    </a>`;
  }

  function syncPauseState() {
    const marquee = grid.querySelector(".discover-marquee");
    if (marquee) marquee.classList.toggle("is-paused", paused);
    if (pauseBtn) pauseBtn.textContent = paused ? "继续滚动" : "暂停滚动";
  }

  function render() {
    const filtered = allShows.filter(s =>
      (region === "all" || s.region === region || !s.region) &&
      (group === "all" || s.group === group)
    );
    if (countEl) countEl.textContent = `${allShows.length} 档`;

    const useMarquee = !expanded && filtered.length > 4;
    grid.classList.toggle("is-grid", !useMarquee);

    if (useMarquee) {
      const rows = filtered.length >= 8
        ? [filtered.filter((_, i) => i % 2 === 0), filtered.filter((_, i) => i % 2 === 1)]
        : [filtered];
      const tracks = rows.map((items, idx) => {
        const dur = Math.max(30, items.length * (idx === 0 ? 5.8 : 7.2));
        const orig = items.map(s => cardHTML(s, false)).join("");
        const dup = items.map(s => cardHTML(s, true)).join("");
        return `<div class="discover-track${idx === 1 ? " reverse" : ""}" style="--marquee-dur:${dur}s">${orig}${dup}</div>`;
      }).join("");
      grid.innerHTML = `<div class="discover-marquee${paused ? " is-paused" : ""}">${tracks}</div>`;
    } else {
      grid.innerHTML = filtered.map(s => cardHTML(s, false)).join("");
    }

    grid.querySelectorAll("img.show-cover").forEach(img => {
      img.addEventListener("error", () => {
        if (img.dataset.fallbackApplied) return;
        img.dataset.fallbackApplied = "1";
        img.src = "assets/icon.svg";
      }, { once: true });
    });

    if (pauseBtn) {
      const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
      pauseBtn.hidden = !useMarquee || Boolean(reduced);
      pauseBtn.textContent = paused ? "继续滚动" : "暂停滚动";
    }
    if (moreWrap && toggleBtn) {
      if (filtered.length > 4) {
        moreWrap.hidden = false;
        toggleBtn.textContent = expanded ? "切回滚动预览" : `查看全部节目（${filtered.length}）`;
      } else {
        moreWrap.hidden = true;
      }
    }
  }

  document.querySelectorAll("#discover-regions .filter-pill").forEach(btn => {
    btn.addEventListener("click", () => {
      region = btn.dataset.region || "all";
      expanded = false;
      document.querySelectorAll("#discover-regions .filter-pill").forEach(b => b.classList.toggle("active", b === btn));
      render();
    });
  });
  document.querySelectorAll("#discover-groups .filter-pill").forEach(btn => {
    btn.addEventListener("click", () => {
      group = btn.dataset.group || "all";
      expanded = false;
      document.querySelectorAll("#discover-groups .filter-pill").forEach(b => b.classList.toggle("active", b === btn));
      render();
    });
  });
  pauseBtn?.addEventListener("click", () => {
    paused = !paused;
    syncPauseState();
  });
  toggleBtn?.addEventListener("click", () => {
    expanded = !expanded;
    render();
  });

  render();
}
initDiscoverCatalog();
