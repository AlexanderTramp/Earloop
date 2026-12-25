// Earloop 使用手册交互：外观同步、目录滚动跟随、页内快速检索与截图放大预览。

const themeBtn = document.getElementById("theme-toggle");
const themePath = document.getElementById("theme-icon-path");
const colorSchemeMeta = document.querySelector('meta[name="color-scheme"]');
const systemDark = matchMedia("(prefers-color-scheme: dark)");

function getStoredTheme() {
  try {
    const v = localStorage.getItem("earloop-theme");
    return v === "dark" || v === "light" ? v : null;
  } catch {
    return null;
  }
}

function getEffectiveDark() {
  const stored = getStoredTheme();
  return stored ? stored === "dark" : systemDark.matches;
}

function syncTheme() {
  const stored = getStoredTheme();
  const dark = stored ? stored === "dark" : systemDark.matches;
  if (stored) {
    document.documentElement.dataset.theme = stored;
    if (colorSchemeMeta) colorSchemeMeta.content = stored;
  } else {
    delete document.documentElement.dataset.theme;
    if (colorSchemeMeta) colorSchemeMeta.content = "light dark";
  }
  if (themeBtn) {
    themeBtn.setAttribute("aria-label", dark ? "切换至浅色主题" : "切换至深色主题");
  }
  if (themePath) {
    themePath.setAttribute(
      "d",
      dark
        ? "M12 3v2m0 14v2m9-9h-2M5 12H3m15.36-6.36-1.41 1.41M7.05 16.95l-1.41 1.41m12.72 0-1.41-1.41M7.05 7.05 5.64 5.64M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z"
        : "M20 14.5A8 8 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z"
    );
  }
}

if (themeBtn) {
  themeBtn.addEventListener("click", () => {
    const target = getEffectiveDark() ? "light" : "dark";
    const systemScheme = systemDark.matches ? "dark" : "light";
    try {
      if (target === systemScheme) {
        localStorage.removeItem("earloop-theme");
      } else {
        localStorage.setItem("earloop-theme", target);
      }
    } catch {}
    syncTheme();
  });
  systemDark.addEventListener("change", syncTheme);
  window.addEventListener("storage", (event) => {
    if (event.key === "earloop-theme") syncTheme();
  });
  syncTheme();
}

// 目录当前章跟随
function initReadingTracker() {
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
  if (!("closedBy" in HTMLDialogElement.prototype)) {
    dialog.addEventListener("click", (event) => {
      if (event.target !== dialog) return;
      const rect = dialog.getBoundingClientRect();
      const inside =
        rect.top <= event.clientY &&
        event.clientY <= rect.top + rect.height &&
        rect.left <= event.clientX &&
        event.clientX <= rect.left + rect.width;
      if (!inside) dialog.close();
    });
  }
}

initLightbox();

function initQQDialog() {
  const dialog = document.getElementById("qq-dialog");
  if (!dialog) return;
  document.querySelectorAll("[data-qq-open]").forEach((btn) => {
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
