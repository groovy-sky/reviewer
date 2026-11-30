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
  const weekLock = document.getElementById("week-lock");
  const yearWheel = document.getElementById("year-wheel");
  const weekWheel = document.getElementById("week-wheel");
  const weekRange = document.getElementById("week-range");
  const themeButtons = Array.from(document.querySelectorAll("[data-theme-choice]"));
  const taxonomy = JSON.parse(document.getElementById("taxonomy-data").textContent);
  const tagData = JSON.parse(document.getElementById("tag-data").textContent);

  const dayMs = 86400000;

  // ISO 8601 weeks in UTC, matching the weekly reports (YYYY-Www).
  function isoWeek(time) {
    const source = new Date(time);
    const date = new Date(Date.UTC(
      source.getUTCFullYear(),
      source.getUTCMonth(),
      source.getUTCDate()
    ));
    date.setUTCDate(date.getUTCDate() + 4 - (date.getUTCDay() || 7));
    const year = date.getUTCFullYear();
    return {
      year,
      week: Math.ceil(((date - Date.UTC(year, 0, 1)) / dayMs + 1) / 7)
    };
  }

  function weekKey(value) {
    return value.year * 100 + value.week;
  }

  function weekID(value) {
    return `${value.year}-W${String(value.week).padStart(2, "0")}`;
  }

  function weeksInYear(year) {
    return isoWeek(Date.UTC(year, 11, 28)).week;
  }

  function weekStart(value) {
    const januaryFourth = Date.UTC(value.year, 0, 4);
    const day = new Date(januaryFourth).getUTCDay() || 7;
    return januaryFourth - (day - 1) * dayMs + (value.week - 1) * 7 * dayMs;
  }

  const areaNames = new Set(tagData.areas);
  const knownTags = tagData.all;
  const knownTagSet = new Set(knownTags);
  const updates = Array.from(container.querySelectorAll(".update"))
    .map((node) => {
      const date = Date.parse(node.dataset.date);
      return {
        node: node.cloneNode(true),
        status: node.dataset.status,
        month: node.dataset.month,
        date,
        week: weekKey(isoWeek(date)),
        tags: JSON.parse(node.dataset.tags)
      };
    })
    .sort((left, right) => right.date - left.date);

  // The lock only turns between the first and the last week that has updates.
  const latestWeek = updates.length > 0 ? isoWeek(updates[0].date) : null;
  const earliestWeek = updates.length > 0
    ? isoWeek(updates[updates.length - 1].date)
    : null;

  function selectableWeek(value) {
    return latestWeek !== null &&
      value.week >= 1 &&
      value.week <= weeksInYear(value.year) &&
      weekKey(value) >= weekKey(earliestWeek) &&
      weekKey(value) <= weekKey(latestWeek);
  }

  function shiftWeek(value, delta) {
    let year = value.year;
    let week = value.week + delta;
    if (week < 1) {
      year -= 1;
      week = weeksInYear(year);
    } else if (week > weeksInYear(year)) {
      year += 1;
      week = 1;
    }
    const shifted = { year, week };
    return selectableWeek(shifted) ? shifted : null;
  }

  function shiftYear(value, delta) {
    const year = value.year + delta;
    if (latestWeek === null || year < earliestWeek.year || year > latestWeek.year) {
      return null;
    }
    const shifted = { year, week: Math.min(value.week, weeksInYear(year)) };
    if (weekKey(shifted) < weekKey(earliestWeek)) {
      return earliestWeek;
    }
    if (weekKey(shifted) > weekKey(latestWeek)) {
      return latestWeek;
    }
    return shifted;
  }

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
    const requestedWeek = /^(\d{4})-W(\d{2})$/.exec(params.get("week") || "");
    const week = requestedWeek
      ? { year: Number(requestedWeek[1]), week: Number(requestedWeek[2]) }
      : latestWeek;
    return {
      week: week !== null && selectableWeek(week) ? week : latestWeek,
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
    url.searchParams.delete("week");
    if (state.week !== null && weekKey(state.week) !== weekKey(latestWeek)) {
      url.searchParams.set("week", weekID(state.week));
    }
    if (state.tags.size > 0) {
      url.searchParams.set("tags", Array.from(state.tags).sort().join(","));
    }
    if (state.group !== "status") {
      url.searchParams.set("group", state.group);
    }
    window.history.replaceState(null, "", url);
  }

  function inSelectedWeek(update) {
    return state.week !== null && update.week === weekKey(state.week);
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

  const rangeFormat = new Intl.DateTimeFormat("en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC"
  });

  function renderWheel(wheel, rows, key, valueText) {
    const strip = wheel.querySelector(".tumbler-strip");
    const previous = Number(wheel.dataset.key);
    strip.replaceChildren(...rows.map((text, index) => {
      const row = document.createElement("span");
      row.textContent = text;
      row.classList.toggle("current", index === 1);
      return row;
    }));
    strip.classList.remove("roll-down", "roll-up");
    if (wheel.dataset.key !== undefined && previous !== key) {
      void strip.offsetWidth;
      strip.classList.add(key > previous ? "roll-down" : "roll-up");
    }
    wheel.dataset.key = String(key);
    wheel.setAttribute("aria-valuenow", rows[1].replace(/\D/g, ""));
    wheel.setAttribute("aria-valuetext", valueText);
  }

  function renderLock() {
    if (state.week === null) {
      weekLock.hidden = true;
      weekRange.hidden = true;
      return;
    }
    const start = weekStart(state.week);
    const range = rangeFormat.formatRange(start, start + 6 * dayMs);
    const yearLabel = (value) => (value ? String(value.year) : "");
    const weekLabel = (value) =>
      (value ? `W${String(value.week).padStart(2, "0")}` : "");
    renderWheel(
      yearWheel,
      [
        state.week.year < latestWeek.year ? String(state.week.year + 1) : "",
        yearLabel(state.week),
        state.week.year > earliestWeek.year ? String(state.week.year - 1) : ""
      ],
      state.week.year,
      String(state.week.year)
    );
    yearWheel.setAttribute("aria-valuemin", String(earliestWeek.year));
    yearWheel.setAttribute("aria-valuemax", String(latestWeek.year));
    renderWheel(
      weekWheel,
      [
        weekLabel(shiftWeek(state.week, 1)),
        weekLabel(state.week),
        weekLabel(shiftWeek(state.week, -1))
      ],
      weekKey(state.week),
      `Week ${state.week.week}, ${range}`
    );
    weekWheel.setAttribute("aria-valuemin", "1");
    weekWheel.setAttribute("aria-valuemax", String(weeksInYear(state.week.year)));
    weekRange.textContent = range;
  }

  function render() {
    const inWeek = updates.filter(inSelectedWeek);
    const matching = inWeek.filter(matches);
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
    emptyResults.textContent = inWeek.length === 0
      ? "No updates in this week."
      : "No updates in this week match the selected tags.";
    legend.hidden = state.group === "status";
    renderLock();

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

  function selectWeek(value) {
    if (value === null || weekKey(value) === weekKey(state.week)) {
      return;
    }
    state.week = value;
    render();
  }

  // Up, a click on the upper half, scrolling up, or dragging down all bring
  // the later value shown above the current one into the window.
  function bindWheel(wheel, shift, first, last) {
    const turn = (delta) => {
      if (state.week !== null) {
        selectWeek(shift(state.week, delta));
      }
    };
    wheel.addEventListener("keydown", (event) => {
      const actions = {
        ArrowUp: () => turn(1),
        ArrowDown: () => turn(-1),
        Home: () => selectWeek(first()),
        End: () => selectWeek(last())
      };
      if (actions[event.key]) {
        event.preventDefault();
        actions[event.key]();
      }
    });
    let lastTurn = 0;
    wheel.addEventListener("wheel", (event) => {
      event.preventDefault();
      if (event.deltaY !== 0 && event.timeStamp - lastTurn > 60) {
        lastTurn = event.timeStamp;
        turn(event.deltaY < 0 ? 1 : -1);
      }
    }, { passive: false });
    let dragY = null;
    let dragged = false;
    wheel.addEventListener("pointerdown", (event) => {
      dragY = event.clientY;
      dragged = false;
      wheel.setPointerCapture(event.pointerId);
    });
    wheel.addEventListener("pointermove", (event) => {
      if (dragY === null || Math.abs(event.clientY - dragY) < 18) {
        return;
      }
      turn(event.clientY > dragY ? 1 : -1);
      dragY = event.clientY;
      dragged = true;
    });
    wheel.addEventListener("pointerup", (event) => {
      if (dragY !== null && !dragged) {
        const box = wheel.getBoundingClientRect();
        turn(event.clientY < box.top + box.height / 2 ? 1 : -1);
      }
      dragY = null;
    });
    wheel.addEventListener("pointercancel", () => {
      dragY = null;
    });
  }

  bindWheel(
    yearWheel,
    shiftYear,
    () => shiftYear(state.week, earliestWeek.year - state.week.year),
    () => shiftYear(state.week, latestWeek.year - state.week.year)
  );
  bindWheel(weekWheel, shiftWeek, () => earliestWeek, () => latestWeek);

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
