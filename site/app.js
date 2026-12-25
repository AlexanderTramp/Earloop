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
document.getElementById("btn-key-z")?.addEventListener("click", () => {
  keyFb.textContent = "↺ 已微退 1.5 秒，立即重听连读处！";
  sbWordTick = Math.max(0, sbWordTick - 2);
});
document.getElementById("btn-key-x")?.addEventListener("click", () => {
  keyFb.textContent = "🐢 已切至 0.75× 慢速回听（1.5 秒后自动恢复原速）";
  window.__setWaveSpeed?.(0.5);
  setTimeout(() => {
    window.__setWaveSpeed?.(1);
    keyFb.textContent = "✓ 已自动恢复 1.0× 原速播放";
  }, 1500);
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

// 8. Auto-sync Latest Stable GitHub Release
async function syncRelease() {
  const repo = "AlexanderTramp/Earloop";
  const res = await fetch(`https://api.github.com/repos/${repo}/releases/latest`);
  if (!res.ok) return;
  const rel = await res.json();
  if (rel.draft || rel.prerelease || !/^v\d+\.\d+\.\d+$/.test(rel.tag_name)) return;
  const ver = rel.tag_name.slice(1);
  const label = document.querySelector("[data-version]");
  if (!label) return;
  label.textContent = "v" + ver;
  document.querySelectorAll("[data-installer]").forEach(a => {
    a.textContent = a.textContent.replace(/v\d+\.\d+\.\d+/, rel.tag_name);
    const file = `Earloop-${ver}-${a.dataset.installer}`;
    a.href = `https://github.com/${repo}/releases/download/${rel.tag_name}/${file}`;
  });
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
