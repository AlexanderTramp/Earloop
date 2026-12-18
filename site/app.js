// ----- the levels tabs -----

document.querySelectorAll("[data-tabs]").forEach((group) => {
  const tabs = [...group.querySelectorAll("[role=tab]")];
  const panels = [...group.querySelectorAll("[role=tabpanel]")];
  const select = (n, focus) => {
    tabs.forEach((tab, i) => {
      tab.setAttribute("aria-selected", String(i === n));
      tab.tabIndex = i === n ? 0 : -1;
      panels[i].hidden = i !== n;
    });
    if (focus) tabs[n].focus();
  };
  tabs.forEach((tab, i) => {
    tab.addEventListener("click", () => select(i));
    tab.addEventListener("keydown", (event) => {
      const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
      if (step) {
        event.preventDefault();
        select((i + step + tabs.length) % tabs.length, true);
      }
    });
  });
});

const appearance = document.getElementById("appearance");
const systemDark = matchMedia("(prefers-color-scheme: dark)");
function syncAppearance() {
  const scheme = document.documentElement.style.colorScheme;
  const dark = scheme ? scheme === "dark" : systemDark.matches;
  appearance.setAttribute("aria-label", dark ? "切换至浅色" : "切换至深色");
  appearance.querySelector("path").setAttribute("d", dark
    ? "M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"
    : "M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z");
  return dark;
}
appearance.addEventListener("click", () => {
  const scheme = syncAppearance() ? "light" : "dark";
  document.documentElement.style.colorScheme = scheme;
  try { localStorage.setItem("color-scheme", scheme); } catch {}
  syncAppearance();
});
systemDark.addEventListener("change", syncAppearance);
syncAppearance();

// Keep the verified static links when offline or rate limited. Only promote
// a newer stable release once all three installers have been published.
async function syncRelease() {
  const repo = "AlexanderTramp/Earloop";
  const response = await fetch("https://api.github.com/repos/" + repo + "/releases/latest");
  if (!response.ok) return;
  const release = await response.json();
  if (release.draft || release.prerelease || !/^v\d+\.\d+\.\d+$/.test(release.tag_name)) return;
  const version = release.tag_name.slice(1);
  const label = document.querySelector("[data-version]");
  if (version.localeCompare(label.textContent, "en", {numeric: true}) <= 0) return;
  const base = "https://github.com/" + repo + "/releases/";
  const installers = [...document.querySelectorAll("[data-installer]")];
  const names = installers.map(a => "Earloop-" + version + "-" + a.dataset.installer);
  if (!names.every(name => release.assets.some(asset => asset.name === name))) return;
  const entry = document.createElement("li");
  const date = new Date(release.published_at);
  entry.id = release.tag_name;
  entry.innerHTML = '<h3><a></a><time></time></h3><p><a>查看此版本的发布说明 ↗</a></p>';
  entry.querySelector("h3 a").textContent = version;
  entry.querySelectorAll("a").forEach(a => a.href = base + "tag/" + release.tag_name);
  const time = entry.querySelector("time");
  time.dateTime = date.toISOString();
  time.textContent = date.toLocaleDateString("zh-CN", {dateStyle: "long", timeZone: "Asia/Shanghai"});
  time.before(document.querySelector(".latest"));
  document.querySelector(".timeline").prepend(entry);
  label.textContent = version;
  installers.forEach((a, i) => a.href = base + "download/" + release.tag_name + "/" + names[i]);
}
syncRelease().catch(() => {});

// Draw the opening over the settled layout. The controls remain real links,
// and cancelling the animation restores the unmodified page immediately.
function introduce() {
  const motion = matchMedia("(prefers-reduced-motion: reduce)");
  const deepLink = location.hash && location.hash !== "#top";
  if (motion.matches || deepLink || scrollY || !Element.prototype.animate || document.hidden) return;

  const layer = document.createElement("div");
  layer.className = "intro";
  layer.setAttribute("aria-hidden", "true");
  document.body.append(layer);
  const animations = [];
  const events = new AbortController();
  const finish = () => {
    events.abort();
    animations.forEach(a => a.cancel());
    layer.remove();
  };
  for (const event of ["pointerdown", "keydown", "scroll", "resize", "pagehide"]) {
    window.addEventListener(event, finish, {passive: true, signal: events.signal});
  }
  motion.addEventListener("change", finish, {signal: events.signal});
  const ease = "cubic-bezier(.22,.8,.24,1)";
  function play(el, frames, delay, duration, easing = ease) {
    const animation = el.animate(frames, {delay, duration, easing, fill: "both"});
    animations.push(animation);
    return animation;
  }
  function mark(cls, x, y, tag = "div") {
    const el = document.createElement(tag);
    el.className = cls;
    el.style.left = x + "px";
    el.style.top = y + "px";
    layer.append(el);
    return el;
  }
  const rect = selector => document.querySelector(selector).getBoundingClientRect();
  const title = rect(".hero h1");
  const cx = innerWidth / 2;
  const cy = title.top + title.height / 2;
  const logo = mark("intro-logo", cx, cy, "img");
  logo.src = "assets/icon.svg";
  logo.style.translate = "-50% -50%";
  play(logo, [
    {opacity: 0, transform: "translateY(18px) scale(.65)"},
    {opacity: 1, transform: "translateY(-3px) scale(1.04)", offset: .32},
    {opacity: 1, transform: "scale(1)", offset: .67},
    {opacity: 0, transform: "translateY(-18px) scale(.8)"}
  ], 0, 760, "ease-in-out");

  // Send the same audio envelope from the mark to both margins. Its
  // outermost beat starts the two vertical guides.
  const edges = rect(".hero .wrap");
  const half = Math.max(0, (edges.width - logo.offsetWidth) / 2 - 12);
  const bars = Math.max(8, Math.floor(half / 8));
  for (const side of [-1, 1]) {
    const x = side < 0 ? edges.left : edges.right;
    const wave = mark(side < 0 ? "signal mirror" : "signal", side < 0 ? x : x - half, cy);
    wave.style.width = half + "px";
    for (let i = 0; i < bars; i++) {
      const t = i / bars;
      const beat = document.createElement("i");
      wave.append(beat);
      beat.style.height = 5 + (1 - t * .6) * (33 + 24 * Math.sin(17 * t)) * Math.abs(Math.cos(43 * t)) + "px";
      play(beat, [
        {opacity: 0, transform: "scaleY(.04)"},
        {opacity: .88, transform: "scaleY(1)", offset: .3},
        {opacity: .55, transform: "scaleY(.16)", offset: .72},
        {opacity: 0, transform: "scaleY(.04)"}
      ], 90 + 430 * t, 440, "ease-in-out");
    }
    const line = mark("guide", x, 0);
    line.style.transformOrigin = "center " + cy + "px";
    play(line, [
      {opacity: 0, transform: "scaleY(0)"},
      {opacity: .7, transform: "scaleY(1)", offset: .5},
      {opacity: 0, transform: "scaleY(1)"}
    ], 530, 890);
  }

  // Each phrase lands on its verb. The marks share the text baseline
  // and disappear together, leaving the heading in its original type.
  document.querySelectorAll(".hero h1 span").forEach((phrase, i) => {
    const start = 710 + i * 250;
    const verb = phrase.querySelector("em");
    const mark = verb.querySelector("svg");
    play(phrase, [
      {opacity: 0, transform: "translateY(.24em)"},
      {opacity: 1, transform: "translateY(0)"}
    ], start, 380);
    play(verb, [
      {opacity: 0, transform: "translateY(.12em) scale(.9)"},
      {opacity: 1, transform: "translateY(-.035em) scale(1.055)", offset: .56},
      {opacity: 1, transform: "none"}
    ], start + 110, 420, "ease-out");
    play(verb, [
      {color: "var(--accent-text)"}, {color: "var(--accent-text)", offset: .55},
      {color: "var(--ink)"}
    ], start + 110, 820, "ease-in-out");
    play(mark, [{opacity: 0}, {opacity: 1, offset: .16}, {opacity: 1, offset: .7}, {opacity: 0}],
      start + 180, 1460 - i * 210, "linear");
  });
  document.querySelectorAll(".listen path").forEach((bar, i) => {
    play(bar, [
      {transform: "scaleY(.12)"}, {transform: "scaleY(1.15)", offset: .34},
      {transform: "scaleY(.45)", offset: .62}, {transform: "scaleY(1)"}
    ], 895 + i * 36, 550, "ease-in-out");
  });
  document.querySelectorAll(".speak path").forEach((arc, i) => {
    play(arc, [
      {opacity: 0, transform: "translateY(-3px) scale(.6)"},
      {opacity: 1, transform: "none"}
    ], 1150 + i * 110, 330);
  });
  play(document.querySelector(".write path"), [
    {strokeDashoffset: 1}, {strokeDashoffset: 0}
  ], 1410, 580, "ease-in-out");
  for (const [selector, delay] of [[".edition", 720], [".hero-lead", 1510], [".hero-actions", 1640]]) {
    play(document.querySelector(selector), [{opacity: 0, transform: "translateY(10px)"}, {opacity: 1, transform: "none"}], delay, 390);
  }
  play(document.querySelector(".preview"), [
    {opacity: 0, clipPath: "inset(0 100% 0 0 round 14px)"},
    {opacity: 1, clipPath: "inset(0 0% 0 0 round 14px)", offset: .72},
    {opacity: 1, clipPath: "inset(-90px round 14px)"}
  ], 1570, 1200, "ease-in-out").onfinish = finish;
}

// Each section draws once, independently of scrolling speed. Observe the
// contents separately so a tall section also works on a narrow screen.
function introduceSections() {
  const motion = matchMedia("(prefers-reduced-motion: reduce)");
  if (motion.matches || !window.IntersectionObserver) return;

  const observer = new IntersectionObserver(entries => {
    for (const {target, isIntersecting} of entries) {
      if (!isIntersecting) continue;
      observer.unobserve(target);
      if (target.matches("h2")) {
        const box = document.createElement("span");
        box.className = "selection";
        box.setAttribute("aria-hidden", "true");
        target.append(box);
        box.addEventListener("animationend", () => box.remove(), {once: true});
        box.addEventListener("animationcancel", () => box.remove(), {once: true});
      }
      target.classList.add("arriving");
    }
  }, {rootMargin: "0px 0px -12% 0px"});

  document.querySelectorAll("main h2, .shot, .facts, .details, .rules, .spacing ol, .platforms, .timeline > li, .ladder")
    .forEach(el => observer.observe(el));
  motion.addEventListener("change", () => observer.disconnect(), {once: true});
}
introduceSections();

// Move the rulers, artwork and reading marker at different rates. Geometry
// comes from layout coordinates so a transform cannot move its own trigger.
function followPage() {
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  const rails = document.querySelector(".margins");
  const hero = document.querySelector(".hero .wrap");
  const preview = document.querySelector(".preview");
  const timeline = document.querySelector(".timeline");
  const sections = [...document.querySelectorAll("main > section")];
  const shots = [...document.querySelectorAll(".shot")];
  const links = document.querySelectorAll("[data-spy]");
  const clamp = x => Math.min(1, Math.max(0, x));
  let pending = 0;
  let active;

  function draw() {
    pending = 0;
    const h = innerHeight;
    const y = Math.max(0, scrollY);
    const focus = y + h * .43;
    const current = sections.findLast(section => section.offsetTop <= focus);
    if (current !== active) {
      active = current;
      rails.style.setProperty("--track", current && current !== sections[0]
        ? getComputedStyle(current).getPropertyValue("--draft") : "var(--accent-text)");
      links.forEach(link => link.setAttribute("aria-current", String(link.hash === "#" + current?.id)));
    }
    if (reduced.matches) return;

    const small = innerWidth <= 880;
    const progress = clamp(y / Math.max(1, document.documentElement.scrollHeight - h));
    const track = rails.offsetHeight;
    const open = clamp(y / Math.max(1, preview.offsetTop - h * .19));
    // Let the last release pass the marker even on a tall display.
    const end = Math.min(timeline.offsetHeight,
      document.documentElement.scrollHeight - h * .57 - timeline.offsetTop);
    const history = clamp((focus - timeline.offsetTop) / Math.max(1, end));
    const lifts = shots.map(shot => {
      const remaining = (shot.offsetTop + shot.offsetHeight - y) / (h + shot.offsetHeight);
      return (clamp(remaining) - .5) * (small ? 26 : 92);
    });

    rails.style.setProperty("--drift", 480 * progress + "px");
    rails.style.setProperty("--ticks", -960 * progress + "px");
    rails.style.setProperty("--read", track * (.07 + .86 * progress) + "px");
    hero.style.setProperty("--lag", Math.min(y * .13, small ? 20 : 44) + "px");
    preview.style.setProperty("--tilt", (small ? 2 : 5) * (1 - open) + "deg");
    preview.style.setProperty("--zoom", 1 - (small ? .025 : .055) * (1 - open));
    shots.forEach((shot, i) => shot.style.setProperty("--lift", lifts[i] + "px"));
    timeline.style.setProperty("--read", history);
  }

  function requestDraw() {
    if (!pending) pending = requestAnimationFrame(draw);
  }
  window.addEventListener("scroll", requestDraw, {passive: true});
  window.addEventListener("resize", requestDraw);
  reduced.addEventListener("change", requestDraw);
  new ResizeObserver(requestDraw).observe(document.body);
  draw();
}
followPage();
introduce();

// 首页「分级练习」真实微交互试玩：三档聆听模式、逐词胶囊高亮与点词查词卡。
function initTryStage() {
  const stage = document.querySelector("[data-try-stage]");
  if (!stage) return;

  const words = [
    { text: "We", key: false, phonetic: "/wiː/", cefr: "A1", def: "pron. 我们" },
    { text: "open", key: true, phonetic: "/ˈoʊpən/", cefr: "A1", def: "v. 开门，营业；打开" },
    { text: "the", key: false, phonetic: "/ðə/", cefr: "A1", def: "art. 这，那" },
    { text: "doors", key: true, phonetic: "/dɔːrz/", cefr: "A1", def: "n. 门；店门（open the doors 表示开始营业）" },
    { text: "at", key: false, phonetic: "/æt/", cefr: "A1", def: "prep. 在（某时刻）" },
    { text: "seven", key: true, phonetic: "/ˈsevən/", cefr: "A1", def: "num. 七；七点钟" },
    { text: "every", key: false, phonetic: "/ˈevri/", cefr: "A1", def: "det. 每一个（every morning 每天早上）" },
    { text: "morning.", key: true, phonetic: "/ˈmɔːrnɪŋ/", cefr: "A1", def: "n. 早晨，上午" }
  ];

  const enEl = stage.querySelector("[data-try-en]");
  const zhEl = stage.querySelector("[data-try-zh]");
  const hintEl = stage.querySelector("[data-try-hint]");
  const revealBtn = stage.querySelector("[data-try-reveal]");
  const playBtn = stage.querySelector("[data-try-play]");
  const modeBtns = [...stage.querySelectorAll("[data-try-mode]")];
  const card = stage.querySelector("[data-try-card]");
  const cardWord = stage.querySelector("[data-card-word]");
  const cardPhonetic = stage.querySelector("[data-card-phonetic]");
  const cardCefr = stage.querySelector("[data-card-cefr]");
  const cardDef = stage.querySelector("[data-card-def]");
  const cardSave = stage.querySelector("[data-card-save]");

  let mode = "sub";
  let revealed = false;
  let playingIndex = -1;
  let timer = 0;
  let selectedIndex = -1;
  const saved = new Set();

  const wordBtns = words.map((w, i) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "try-word" + (w.key ? " is-key" : "");
    btn.textContent = w.text;
    btn.addEventListener("click", () => {
      if (btn.classList.contains("is-masked")) {
        revealed = true;
        render();
        return;
      }
      selectedIndex = i;
      openCard(i);
    });
    enEl.append(btn);
    return btn;
  });

  function openCard(i) {
    const w = words[i];
    cardWord.textContent = w.text.replace(/[.,!?]+$/, "");
    cardPhonetic.textContent = w.phonetic;
    cardCefr.textContent = w.cefr;
    cardDef.textContent = w.def;
    const isSaved = saved.has(i);
    cardSave.setAttribute("aria-pressed", String(isSaved));
    cardSave.textContent = isSaved ? "已收藏" : "收藏生词";
    card.hidden = false;
  }

  function closeCard() {
    card.hidden = true;
    selectedIndex = -1;
  }

  function stopPlay() {
    clearInterval(timer);
    timer = 0;
    playingIndex = -1;
    playBtn.setAttribute("aria-label", "试看逐词高亮");
    playBtn.querySelector("path").setAttribute("d", "M8 5.5v13l11-6.5z");
    render();
  }

  function startPlay() {
    if (timer) {
      stopPlay();
      return;
    }
    playingIndex = 0;
    playBtn.setAttribute("aria-label", "暂停逐词高亮");
    playBtn.querySelector("path").setAttribute("d", "M7 5.5h3.5v13H7zm6.5 0H17v13h-3.5z");
    render();
    timer = setInterval(() => {
      playingIndex += 1;
      if (playingIndex >= words.length) {
        stopPlay();
      } else {
        render();
      }
    }, 340);
  }

  function render() {
    const isBlind = mode !== "sub";
    revealBtn.hidden = !isBlind;
    revealBtn.textContent = revealed ? "隐藏原句" : "查看原句";
    zhEl.classList.toggle("is-hidden", isBlind && !revealed);

    if (mode === "sub") {
      hintEl.textContent = "点击任意单词查释义，或点播放按钮看逐词高亮";
    } else if (mode === "key") {
      hintEl.textContent = revealed ? "已显示原句，可点击任意单词查释义" : "仅保留关键词，点击空位或「查看原句」核对";
    } else {
      hintEl.textContent = revealed ? "已显示原句，可再次隐藏继续盲听" : "完全盲听隐藏字幕与译文，不剧透答案";
    }

    wordBtns.forEach((btn, i) => {
      const masked =
        !revealed &&
        ((mode === "key" && !words[i].key) || mode === "blind");
      btn.classList.toggle("is-masked", masked);
      btn.classList.toggle("is-saved", saved.has(i));
      btn.classList.toggle("is-active", playingIndex === i && !masked);
      btn.classList.toggle("is-read", playingIndex > i && !masked);
      btn.classList.toggle("is-upcoming", playingIndex >= 0 && playingIndex < i && !masked);
    });
  }

  modeBtns.forEach((btn) => {
    btn.addEventListener("click", () => {
      mode = btn.dataset.tryMode;
      revealed = false;
      closeCard();
      modeBtns.forEach((b) => b.setAttribute("aria-pressed", String(b === btn)));
      render();
    });
  });

  revealBtn.addEventListener("click", () => {
    revealed = !revealed;
    if (!revealed) closeCard();
    render();
  });

  playBtn.addEventListener("click", startPlay);

  cardSave.addEventListener("click", () => {
    if (selectedIndex < 0) return;
    if (saved.has(selectedIndex)) saved.delete(selectedIndex);
    else saved.add(selectedIndex);
    openCard(selectedIndex);
    render();
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !card.hidden) closeCard();
  });

  render();
}
initTryStage();
