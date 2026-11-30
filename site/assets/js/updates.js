(() => {
  "use strict";

  const root = document.documentElement;
  const toolbar = document.getElementById("toolbar");
  const container = document.getElementById("updates");
  const tagMenu = document.getElementById("tag-menu");
  const tagOptions = document.getElementById("tag-options");
  const tagCount = document.getElementById("tag-count");
  const groupBy = document.getElementById("group-by");
  const activeFilters = document.getElementById("active-filters");
  const selectedTagsElement = document.getElementById("selected-tags");
  const clearFilters = document.getElementById("clear-filters");
  const resultCount = document.getElementById("result-count");
  const emptyResults = document.getElementById("empty-results");
  const legend = document.getElementById("legend");
  const themeButtons = Array.from(document.querySelectorAll("[data-theme-choice]"));
  const taxonomy = JSON.parse(document.getElementById("taxonomy-data").textContent);
  const tagData = JSON.parse(document.getElementById("tag-data").textContent);

  const areaNames = new Set(tagData.areas);
  const knownTags = tagData.all;
  const knownTagSet = new Set(knownTags);
  const updates = Array.from(container.querySelectorAll(".update"))
    .map((node) => ({
      node: node.cloneNode(true),
      status: node.dataset.status,
      month: node.dataset.month,
      date: Date.parse(node.dataset.date),
      tags: JSON.parse(node.dataset.tags)
    }))
    .sort((left, right) => right.date - left.date);

  function populateTagFilter() {
    const groups = [
      ["Areas", knownTags.filter((tag) => areaNames.has(tag))],
      ["Feeds", knownTags.filter((tag) => !areaNames.has(tag))]
    ];
    for (const [label, values] of groups) {
      if (values.length === 0) {
        continue;
      }
      const fieldset = document.createElement("fieldset");
      const legendElement = document.createElement("legend");
      legendElement.textContent = label;
      fieldset.append(legendElement);
      for (const value of values) {
        const option = document.createElement("label");
        const checkbox = document.createElement("input");
        checkbox.type = "checkbox";
        checkbox.value = value;
        option.append(checkbox, value);
        fieldset.append(option);
      }
      tagOptions.append(fieldset);
    }
  }

  function readURLState() {
    const params = new URLSearchParams(window.location.search);
    const requestedTags = (params.get("tags") || "")
      .split(",")
      .filter((tag) => knownTagSet.has(tag));
    const requestedGroup = params.get("group");
    return {
      tags: new Set(requestedTags),
      group: ["status", "tag", "month"].includes(requestedGroup)
        ? requestedGroup
        : "status"
    };
  }

  let state = readURLState();

  function syncURL() {
    const url = new URL(window.location.href);
    url.searchParams.delete("tags");
    url.searchParams.delete("group");
    if (state.tags.size > 0) {
      url.searchParams.set("tags", Array.from(state.tags).sort().join(","));
    }
    if (state.group !== "status") {
      url.searchParams.set("group", state.group);
    }
    window.history.replaceState(null, "", url);
  }

  function matches(update) {
    if (state.tags.size === 0) {
      return true;
    }
    return update.tags.some((tag) => state.tags.has(tag));
  }

  function createGroup(definition) {
    const section = document.createElement("section");
    section.className = "update-group";
    section.dataset.groupKey = definition.key;
    const title = document.createElement("h2");
    if (state.group === "status") {
      section.dataset.status = definition.key;
      const swatch = document.createElement("span");
      swatch.className = "swatch";
      swatch.setAttribute("aria-hidden", "true");
      title.append(swatch);
    }
    const count = document.createElement("span");
    count.className = "group-count";
    count.textContent = String(definition.updates.length);
    title.append(definition.heading, " ", count);
    const items = document.createElement("div");
    items.className = "group-items";
    for (const update of definition.updates) {
      items.append(update.node.cloneNode(true));
    }
    section.append(title, items);
    return section;
  }

  function groupDefinitions(matching) {
    if (state.group === "status") {
      return taxonomy.states.map((definition) => ({
        key: definition.slug,
        heading: definition.heading,
        updates: matching.filter((update) => update.status === definition.slug)
      }));
    }
    if (state.group === "month") {
      const months = Array.from(new Set(matching.map((update) => update.month)))
        .sort()
        .reverse();
      return months.map((month) => ({
        key: month,
        heading: formatMonth(month),
        updates: matching.filter((update) => update.month === month)
      }));
    }
    const tags = state.tags.size > 0
      ? Array.from(state.tags).sort()
      : Array.from(new Set(matching.flatMap((update) => update.tags))).sort();
    return tags.map((tag) => ({
      key: tag,
      heading: tag,
      updates: matching.filter((update) => update.tags.includes(tag))
    }));
  }

  function formatMonth(value) {
    const date = new Date(`${value}-01T00:00:00Z`);
    return new Intl.DateTimeFormat("en", {
      month: "long",
      year: "numeric",
      timeZone: "UTC"
    }).format(date);
  }

  function render() {
    const matching = updates.filter(matches);
    const fragment = document.createDocumentFragment();
    for (const definition of groupDefinitions(matching)) {
      if (definition.updates.length > 0) {
        fragment.append(createGroup(definition));
      }
    }
    container.replaceChildren(fragment);
    resultCount.textContent =
      `${matching.length} ${matching.length === 1 ? "update" : "updates"}`;
    emptyResults.hidden = matching.length !== 0;
    legend.hidden = state.group === "status";

    for (const checkbox of tagOptions.querySelectorAll("input")) {
      checkbox.checked = state.tags.has(checkbox.value);
    }
    tagCount.textContent = state.tags.size > 0 ? String(state.tags.size) : "";
    groupBy.value = state.group;
    activeFilters.hidden = state.tags.size === 0;
    selectedTagsElement.replaceChildren();
    for (const tag of Array.from(state.tags).sort()) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "selected-tag";
      button.dataset.removeTag = tag;
      button.textContent = tag;
      selectedTagsElement.append(button);
    }
    syncURL();
  }

  tagOptions.addEventListener("change", (event) => {
    if (event.target.checked) {
      state.tags.add(event.target.value);
    } else {
      state.tags.delete(event.target.value);
    }
    render();
  });

  document.addEventListener("click", (event) => {
    if (tagMenu.open && !tagMenu.contains(event.target)) {
      tagMenu.open = false;
    }
  });

  tagMenu.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && tagMenu.open) {
      tagMenu.open = false;
      tagMenu.querySelector("summary").focus();
    }
  });

  groupBy.addEventListener("change", () => {
    state.group = groupBy.value;
    render();
  });

  clearFilters.addEventListener("click", () => {
    state.tags.clear();
    render();
  });

  selectedTagsElement.addEventListener("click", (event) => {
    const button = event.target.closest("[data-remove-tag]");
    if (!button) {
      return;
    }
    state.tags.delete(button.dataset.removeTag);
    render();
  });

  // The summary popover is fixed-position so it can leave the grid; keep it
  // inside the viewport and below the sticky toolbar.
  const hoverCapable = window.matchMedia("(hover: hover)");
  let placed = null;

  function placeDetail(article) {
    const detail = article.querySelector(".update-detail");
    if (!detail || !hoverCapable.matches) {
      return;
    }
    const margin = 8;
    const gap = 6;
    const viewportWidth = root.clientWidth;
    const viewportHeight = window.innerHeight;
    const ceiling = toolbar.getBoundingClientRect().bottom + margin;
    detail.style.setProperty(
      "--detail-max-height",
      `${Math.max(viewportHeight - ceiling - margin, 0)}px`
    );
    const anchor = article.getBoundingClientRect();
    const width = detail.offsetWidth;
    const height = detail.offsetHeight;
    let left = Math.max(margin, Math.min(anchor.left, viewportWidth - width - margin));
    let top;
    if (anchor.bottom + gap + height <= viewportHeight - margin) {
      top = anchor.bottom + gap;
    } else if (anchor.top - gap - height >= ceiling) {
      top = anchor.top - gap - height;
    } else {
      top = Math.max(ceiling, Math.min(anchor.top, viewportHeight - margin - height));
      if (anchor.right + gap + width <= viewportWidth - margin) {
        left = anchor.right + gap;
      } else if (anchor.left - gap - width >= margin) {
        left = anchor.left - gap - width;
      }
    }
    detail.style.setProperty("--detail-top", `${top}px`);
    detail.style.setProperty("--detail-left", `${left}px`);
    placed = article;
  }

  function placeFromEvent(event) {
    const article = event.target.closest(".update");
    if (article) {
      placeDetail(article);
    }
  }

  function replace() {
    if (placed && placed.isConnected && placed.matches(":hover, :focus-within")) {
      placeDetail(placed);
    } else {
      placed = null;
    }
  }

  container.addEventListener("mouseover", placeFromEvent);
  container.addEventListener("focusin", placeFromEvent);
  window.addEventListener("scroll", replace, { passive: true });
  window.addEventListener("resize", replace);

  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)");

  function systemTheme() {
    return prefersDark.matches ? "dark" : "light";
  }

  function syncThemeButtons() {
    const current = ["light", "dark"].includes(root.dataset.theme)
      ? root.dataset.theme
      : systemTheme();
    for (const button of themeButtons) {
      button.setAttribute(
        "aria-pressed",
        button.dataset.themeChoice === current ? "true" : "false"
      );
    }
  }

  // Choosing the theme the system already uses clears the override, so the
  // page follows the system setting again.
  function chooseTheme(choice) {
    const override = choice === systemTheme() ? null : choice;
    if (override) {
      root.dataset.theme = override;
    } else {
      delete root.dataset.theme;
    }
    try {
      if (override) {
        localStorage.setItem("reviewer-theme", override);
      } else {
        localStorage.removeItem("reviewer-theme");
      }
    } catch (_) {}
    syncThemeButtons();
  }

  for (const button of themeButtons) {
    button.addEventListener("click", () => chooseTheme(button.dataset.themeChoice));
  }
  prefersDark.addEventListener("change", syncThemeButtons);

  populateTagFilter();
  syncThemeButtons();
  render();
})();
