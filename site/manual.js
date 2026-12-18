// Earloop 使用手册交互：外观同步、目录滚动跟随、页内快速检索与截图放大预览。

const appearance = document.getElementById("appearance");
const systemDark = matchMedia("(prefers-color-scheme: dark)");

function syncAppearance() {
  const scheme = document.documentElement.style.colorScheme;
  const dark = scheme ? scheme === "dark" : systemDark.matches;
  appearance.setAttribute("aria-label", dark ? "切换至浅色" : "切换至深色");
  appearance.querySelector("path").setAttribute(
    "d",
    dark
      ? "M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"
      : "M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z"
  );
  return dark;
}

if (appearance) {
  appearance.addEventListener("click", () => {
    const scheme = syncAppearance() ? "light" : "dark";
    document.documentElement.style.colorScheme = scheme;
    try {
      localStorage.setItem("color-scheme", scheme);
    } catch {}
    syncAppearance();
  });
  systemDark.addEventListener("change", syncAppearance);
  syncAppearance();
}

// 侧边纸张刻度尺与目录当前章跟随
function initReadingTracker() {
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  const rails = document.querySelector(".margins");
  const targets = [...document.querySelectorAll(".manual-section[id], .manual-block[id]")];
  const tocLinks = [...document.querySelectorAll(".manual-toc a[href^='#']")];
  const mobileToc = document.querySelector(".toc-mobile");
  let pending = 0;
  let activeId = "";

  if (mobileToc) {
    mobileToc.querySelectorAll("a").forEach((link) => {
      link.addEventListener("click", () => {
        mobileToc.open = false;
      });
    });
  }

  function update() {
    pending = 0;
    const h = innerHeight;
    const y = Math.max(0, scrollY);

    if (rails && !reduced.matches) {
      const progress = Math.min(1, Math.max(0, y / Math.max(1, document.documentElement.scrollHeight - h)));
      const track = rails.offsetHeight;
      rails.style.setProperty("--drift", 480 * progress + "px");
      rails.style.setProperty("--ticks", -960 * progress + "px");
      rails.style.setProperty("--read", track * (0.07 + 0.86 * progress) + "px");
    }

    const visibleTargets = targets.filter((el) => !el.hidden);
    if (!visibleTargets.length) return;
    const focus = y + Math.min(220, h * 0.28);
    let current = visibleTargets[0];
    for (const el of visibleTargets) {
      if (el.offsetTop <= focus) current = el;
      else break;
    }

    if (current.id !== activeId) {
      activeId = current.id;
      const parentSection = current.closest(".manual-section");
      const activeIds = new Set([activeId]);
      if (parentSection) activeIds.add(parentSection.id);

      tocLinks.forEach((link) => {
        const id = link.getAttribute("href").slice(1);
        if (activeIds.has(id)) {
          link.setAttribute("aria-current", "location");
        } else {
          link.removeAttribute("aria-current");
        }
      });
    }
  }

  function requestUpdate() {
    if (!pending) pending = requestAnimationFrame(update);
  }

  window.addEventListener("scroll", requestUpdate, { passive: true });
  window.addEventListener("resize", requestUpdate);
  reduced.addEventListener("change", requestUpdate);
  update();
  return requestUpdate;
}

const refreshTracker = initReadingTracker();

// 页内快速检索：按词组实时过滤章节与常见问答
function initManualSearch() {
  const input = document.getElementById("manual-filter");
  const clearBtn = document.getElementById("manual-filter-clear");
  const resetBtn = document.getElementById("manual-filter-reset");
  const status = document.getElementById("manual-filter-status");
  const emptyBox = document.getElementById("manual-empty");
  const sections = [...document.querySelectorAll(".manual-section")];
  const tocItems = [...document.querySelectorAll(".manual-toc .toc-list > li")];

  if (!input) return;

  function applyFilter() {
    const raw = input.value.trim();
    const tokens = raw
      .toLowerCase()
      .split(/\s+/)
      .filter(Boolean);

    clearBtn.hidden = raw.length === 0;

    if (!tokens.length) {
      sections.forEach((sec) => {
        sec.hidden = false;
        sec.querySelectorAll(".manual-block, .faq-list details").forEach((el) => {
          el.hidden = false;
        });
      });
      tocItems.forEach((li) => li.classList.remove("is-dimmed"));
      emptyBox.hidden = true;
      status.textContent = "";
      refreshTracker();
      return;
    }

    let matchedBlocks = 0;
    const matchedSectionIds = new Set();

    sections.forEach((sec) => {
      const secTitle = (sec.querySelector(":scope > h2")?.textContent || "").toLowerCase();
      const secLead = (sec.querySelector(":scope > .section-lead")?.textContent || "").toLowerCase();
      const secHeaderMatches = tokens.every((t) => secTitle.includes(t) || secLead.includes(t));

      const blocks = [...sec.querySelectorAll(":scope > .manual-block")];
      let visibleInSection = 0;

      blocks.forEach((block) => {
        const text = block.textContent.toLowerCase();
        const keywords = (block.dataset.keywords || "").toLowerCase();
        const hit = secHeaderMatches || tokens.every((t) => text.includes(t) || keywords.includes(t));
        block.hidden = !hit;
        if (hit) {
          visibleInSection += 1;
          matchedBlocks += 1;
          // 命中 FAQ 时自动展开匹配项
          block.querySelectorAll("details").forEach((d) => {
            const dText = d.textContent.toLowerCase();
            const dHit = tokens.every((t) => dText.includes(t));
            d.hidden = !dHit && !secHeaderMatches;
            if (dHit) d.open = true;
          });
        }
      });

      sec.hidden = visibleInSection === 0;
      if (visibleInSection > 0) matchedSectionIds.add(sec.id);
    });

    tocItems.forEach((li) => {
      const link = li.querySelector(":scope > a");
      const id = link ? link.getAttribute("href").slice(1) : "";
      li.classList.toggle("is-dimmed", !matchedSectionIds.has(id));
    });

    emptyBox.hidden = matchedBlocks > 0;
    status.textContent =
      matchedBlocks > 0 ? `找到 ${matchedBlocks} 处相关内容` : "未找到匹配内容";
    refreshTracker();
  }

  const clear = () => {
    input.value = "";
    applyFilter();
    input.focus();
  };

  input.addEventListener("input", applyFilter);
  input.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && input.value) {
      event.preventDefault();
      clear();
    }
  });
  clearBtn?.addEventListener("click", clear);
  resetBtn?.addEventListener("click", clear);
}

initManualSearch();

// 设计稿点击放大预览（原生 <dialog>）
function initLightbox() {
  const dialog = document.getElementById("lightbox");
  const img = document.getElementById("lightbox-img");
  const caption = document.getElementById("lightbox-caption");
  const closeBtn = document.getElementById("lightbox-close");
  if (!dialog || !img) return;

  document.querySelectorAll(".shot-trigger").forEach((btn) => {
    btn.addEventListener("click", () => {
      const source = btn.querySelector("img");
      if (!source) return;
      img.src = source.currentSrc || source.src;
      img.alt = source.alt;
      caption.textContent = btn.closest("figure")?.querySelector("figcaption")?.textContent || source.alt;
      dialog.showModal();
    });
  });

  closeBtn?.addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
}

initLightbox();
