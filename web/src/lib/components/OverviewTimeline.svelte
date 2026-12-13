<script lang="ts">
  // "Timeline" overview (Gantt): one bar per project from its start date (or
  // creation date) to its due date, in the customer's color; the filled part and
  // the label at its start show the progress. Rows are grouped by customer,
  // status or person responsible (or not at all), groups collapse. Zoom: week,
  // month or quarter. Writers drag a bar to move it, or its ends to change the
  // start / due date. The model (zoom, groups, colors) is in schedule.ts.
  import { SvelteSet } from 'svelte/reactivity';
  import { goto } from '$app/navigation';
  import { canWrite } from '$lib/session.svelte';
  import { fmtDate, locale, t } from '$lib/i18n.svelte';
  import { statusDotCls, statusDotStyle, statusLabel } from '$lib/projectStatus';
  import { pct, timelineRange, type OvCustomer, type OvProject } from '$lib/projectQuery';
  import { customerHex, parseZoom, timelineGroups, tint, TIMELINE_GROUPS, TIMELINE_ZOOMS, zoomAnchor, zoomRange, zoomShift, type TimelineGroupBy, type TimelineZoom } from '$lib/schedule';
  import { patchProject } from '$lib/projectActions';
  import { addMonths, dayOfMonth, fromDay, isoWeek, monthLabel, monthStart, toDay, weekday } from '$lib/dates';
  import ProjectMenu from './ProjectMenu.svelte';
  import Icon from './Icon.svelte';
  import EntityIcon from './EntityIcon.svelte';

  let { groups, today }: { groups: OvCustomer[]; today: string } = $props();

  // ---- Zoom and grouping (remembered per browser) -------------------------------------------
  const ZOOM_KEY = 'timeline-zoom';
  const GROUP_KEY = 'timeline-group';
  const load = (key: string) => {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  };
  const store = (key: string, v: string) => {
    try {
      localStorage.setItem(key, v);
    } catch {
      /* ignore */
    }
  };
  let zoom = $state<TimelineZoom>(parseZoom(load(ZOOM_KEY)));
  const storedGroup = load(GROUP_KEY) as TimelineGroupBy | null;
  let groupBy = $state<TimelineGroupBy>(storedGroup && TIMELINE_GROUPS.includes(storedGroup) ? storedGroup : 'customer');

  const todayDay = $derived(toDay(today));
  // svelte-ignore state_referenced_locally
  let anchor = $state(zoomAnchor(zoom, toDay(today)));
  const [from, to] = $derived(zoomRange(zoom, anchor)); // [from, to)
  const span = $derived(to - from);
  function setZoom(z: TimelineZoom) {
    zoom = z;
    anchor = zoomAnchor(z, todayDay);
    store(ZOOM_KEY, z);
  }
  function setGroup(g: TimelineGroupBy) {
    groupBy = g;
    store(GROUP_KEY, g);
  }

  const NAME_W = 240; // px, left column
  const MIN_DAY_W: Record<TimelineZoom, number> = { week: 60, month: 22, quarter: 9 };
  let boxW = $state(0); // width of the scroll container
  // days fill the width, never narrower than the zoom's minimum (then it scrolls)
  const dayW = $derived(Math.max(MIN_DAY_W[zoom], (boxW - NAME_W - 2) / span));
  const dayView = $derived(zoom !== 'quarter');

  // ---- Rows ------------------------------------------------------------------------------------
  const rows = $derived(timelineGroups(groups, groupBy, { status: statusLabel, noOwner: t('project.noOwner'), all: t('timeline.allProjects') }));
  const collapsed = new SvelteSet<string>();
  const toggle = (key: string) => (collapsed.has(key) ? collapsed.delete(key) : collapsed.add(key));

  // header: calendar weeks and days (week, month) or months and weeks (quarter)
  const days = $derived(Array.from({ length: span }, (_, i) => from + i));
  const weekStarts = $derived(days.filter((d) => weekday(d) === 0));
  const months = $derived.by(() => {
    const out: { day: number; label: string }[] = [];
    for (let m = monthStart(from); m < to; m = addMonths(m, 1)) out.push({ day: Math.max(m, from), label: monthLabel(m, locale(), m <= from) });
    // a month cut off at the start (e.g. 30 November before December) gets no label when
    // the next one follows too closely: the two would overlap
    return out.filter((m, i) => i + 1 >= out.length || (out[i + 1].day - m.day) * dayW >= 110);
  });

  // ---- Dragging ----------------------------------------------------------------------------------
  const editable = canWrite();
  type Mode = 'move' | 'start' | 'end';
  let drag = $state<{ id: number; mode: Mode; x0: number; delta: number; moved: boolean } | null>(null);

  function down(e: PointerEvent, p: OvProject, mode: Mode) {
    if (e.button !== 0) return;
    e.stopPropagation();
    if (!editable) return;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    drag = { id: p.id, mode, x0: e.clientX, delta: 0, moved: false };
  }
  function move(e: PointerEvent) {
    if (!drag) return;
    const dx = e.clientX - drag.x0;
    if (Math.abs(dx) > 3) drag.moved = true;
    drag.delta = Math.round(dx / dayW);
  }
  // range of a bar while it is being dragged
  function shown(p: OvProject): [number, number] {
    const [s, e] = timelineRange(p);
    if (!drag || drag.id !== p.id) return [s, e];
    const d = drag.delta;
    if (drag.mode === 'move') return [s + d, e + d];
    if (drag.mode === 'start') return [Math.min(s + d, e), e];
    return [s, Math.max(e + d, s)];
  }
  function up(p: OvProject) {
    if (!drag) return;
    const { moved, delta, mode } = drag;
    const [s, e] = shown(p);
    drag = null;
    if (!moved) {
      if (mode === 'move') goto(`/projects/${p.id}`);
      return;
    }
    if (!delta) return;
    const body: { start_date?: string; due_date?: string } = {};
    if (mode !== 'end') body.start_date = fromDay(s);
    // without a due date only the start moves
    if (mode !== 'start' && (p.due_date || mode === 'end')) body.due_date = fromDay(e);
    patchProject(p.id, body);
  }

  let menu = $state<{ project: OvProject; x: number; y: number } | null>(null);
  function projectMenu(e: MouseEvent, project: OvProject) {
    e.preventDefault();
    menu = { project, x: e.clientX, y: e.clientY };
  }

  const width = $derived(NAME_W + span * dayW);
  const x = (day: number) => (day - from) * dayW;
  const todayX = $derived(NAME_W + x(todayDay) + dayW / 2);
  // weekends shaded (pattern aligned to the Monday "from"); not in the quarter, where the
  // narrow days would turn it into a stripe pattern
  const weekendBg = $derived(
    dayView ? `background-image:repeating-linear-gradient(90deg,transparent 0 ${5 * dayW}px,var(--weekend) ${5 * dayW}px ${7 * dayW}px);background-position-x:${NAME_W}px` : ''
  );
  const title = $derived(`${fmtDate(fromDay(from))} – ${fmtDate(fromDay(to - 1))}`);
  const LABEL_MIN = 46; // px: below this the progress label sits on the light part of the bar
</script>

<svelte:window onpointermove={move} />

<div class="mb-3 flex flex-wrap items-center gap-2">
  <h2 class="min-w-44 text-lg font-semibold tabular-nums" data-testid="timeline-title">{title}</h2>
  <button type="button" class="btn-ghost px-1.5!" onclick={() => (anchor = zoomShift(zoom, anchor, -1))} aria-label={t('calendar.prev')} title={t('calendar.prev')}>
    <Icon name="chevron" size={16} class="rotate-180" />
  </button>
  <button type="button" class="btn-ghost px-1.5!" onclick={() => (anchor = zoomShift(zoom, anchor, 1))} aria-label={t('calendar.next')} title={t('calendar.next')}>
    <Icon name="chevron" size={16} />
  </button>
  <button type="button" class="btn-outline py-1!" onclick={() => (anchor = zoomAnchor(zoom, todayDay))}>{t('calendar.today')}</button>
  <div class="ml-auto flex flex-wrap items-center gap-2">
    <div class="inline-flex gap-0.5 rounded-lg bg-zinc-100 p-0.5 text-sm dark:bg-zinc-800/70" role="group" aria-label={t('timeline.zoom')}>
      {#each TIMELINE_ZOOMS as z (z)}
        <button type="button" class="rounded-md px-2.5 py-0.5 {zoom === z ? 'seg-on' : 'sel-off font-medium'}" aria-pressed={zoom === z} onclick={() => setZoom(z)}>
          {t(`timeline.${z}`)}
        </button>
      {/each}
    </div>
    <label class="flex items-center gap-1.5 rounded-lg bg-zinc-100 py-0.5 pl-2.5 text-sm font-medium dark:bg-zinc-800/70">
      {t('timeline.groupedBy')}:
      <select class="cursor-pointer rounded-md bg-transparent py-0.5 pr-1 font-semibold outline-none" value={groupBy} onchange={(e) => setGroup(e.currentTarget.value as TimelineGroupBy)} data-testid="timeline-group">
        {#each TIMELINE_GROUPS as g (g)}
          <option value={g}>{t(g === 'none' ? 'timeline.group.none' : `filter.group.${g}`)}</option>
        {/each}
      </select>
    </label>
  </div>
</div>

<div bind:clientWidth={boxW} class="surface overflow-x-auto rounded-xl border border-zinc-200 dark:border-zinc-800 [--weekend:rgb(0_0_0/0.035)] dark:[--weekend:rgb(255_255_255/0.035)]">
  <div class="relative text-sm" style:width="{width}px" style={weekendBg}>
    <!-- header: calendar weeks / months, then days / weeks -->
    <div class="sticky top-0 z-20 border-b border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900">
      <!-- the "Today" marker has its own line above the week / month labels -->
      <div class="flex h-9">
        <div class="sticky left-0 z-10 shrink-0 border-r border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900" style:width="{NAME_W}px"></div>
        <div class="relative flex-1">
          {#if dayView}
            {#each weekStarts as d (d)}
              <span class="absolute top-0 h-full border-l border-zinc-200 px-1.5 pt-[1.15rem] text-[11px] font-semibold whitespace-nowrap text-zinc-600 dark:border-zinc-800 dark:text-zinc-300" style:left="{x(d)}px">
                {t('calendar.weekShort')}
                {isoWeek(d)}
              </span>
            {/each}
          {:else}
            {#each months as m (m.day)}
              <span class="absolute top-0 h-full border-l border-zinc-200 px-1.5 pt-[1.15rem] text-[11px] font-semibold whitespace-nowrap text-zinc-600 capitalize dark:border-zinc-800 dark:text-zinc-300" style:left="{x(m.day)}px">
                {m.label}
              </span>
            {/each}
          {/if}
          {#if todayDay >= from && todayDay < to}
            <span class="absolute top-0.5 z-10 -translate-x-1/2 rounded bg-red-600 px-1.5 py-px text-[10px] font-semibold text-white shadow-xs" style:left="{x(todayDay) + dayW / 2}px" data-testid="timeline-today-label">
              {t('calendar.today')}
            </span>
          {/if}
        </div>
      </div>
      <div class="flex h-5 text-[10px] text-zinc-500 dark:text-zinc-400">
        <div class="sticky left-0 z-10 shrink-0 border-r border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900" style:width="{NAME_W}px"></div>
        <div class="relative flex-1">
          {#if dayView}
            {#each days as d (d)}
              <span
                class="absolute top-0 flex h-full items-center justify-center tabular-nums {d === todayDay ? 'font-bold text-red-600 dark:text-red-400' : weekday(d) >= 5 ? 'text-zinc-400 dark:text-zinc-500' : ''}"
                style:left="{x(d)}px"
                style:width="{dayW}px"
                title={fmtDate(fromDay(d))}>
                {dayOfMonth(d)}
              </span>
            {/each}
          {:else}
            {#each weekStarts as d (d)}
              <span class="absolute top-0 flex h-full items-center border-l border-zinc-100 pl-1 tabular-nums dark:border-zinc-800/60" style:left="{x(d)}px">{isoWeek(d)}</span>
            {/each}
          {/if}
        </div>
      </div>
    </div>

    <!-- today: red line through all rows -->
    {#if todayDay >= from && todayDay < to}
      <div class="pointer-events-none absolute top-0 bottom-0 z-10 w-0.5 -translate-x-1/2 bg-red-600 dark:bg-red-500" style:left="{todayX}px" data-testid="timeline-today"></div>
    {/if}

    {#each rows as g (g.key)}
      {@const open = !collapsed.has(g.key)}
      <div class="flex h-8 items-center border-b border-zinc-100 bg-zinc-50/80 dark:border-zinc-800/70 dark:bg-zinc-900/60">
        <div class="sticky left-0 z-10 flex h-full shrink-0 items-center gap-2 border-r border-zinc-200 bg-zinc-50 px-2 font-semibold dark:border-zinc-800 dark:bg-zinc-900" style:width="{NAME_W}px">
          <button type="button" class="rounded p-0.5 text-zinc-400 hover:text-zinc-700 dark:hover:text-zinc-200" onclick={() => toggle(g.key)} aria-expanded={open} aria-label={g.label}>
            <Icon name="chevronDown" size={14} class="transition-transform {open ? '' : '-rotate-90'}" />
          </button>
          {#if g.status}
            <span class="size-2.5 shrink-0 rounded-full {statusDotCls(g.status)}" style={statusDotStyle(g.status)}></span>
          {:else if g.color}
            <span class="size-2.5 shrink-0 rounded-sm" style:background-color={g.color}></span>
          {/if}
          {#if g.customer}
            <a href="/customers/{g.customer.id}" class="min-w-0 truncate hover:underline">{g.label}</a>
          {:else}
            <span class="min-w-0 truncate">{g.label}</span>
          {/if}
          <span class="text-xs font-normal text-zinc-400 tabular-nums">{g.projects.length}</span>
        </div>
      </div>
      {#if open}
        {#each g.projects as p (p.id)}
          {@const [s, e] = shown(p)}
          {@const c = customerHex(p.customer)}
          {@const left = x(s)}
          {@const w = Math.max((e - s + 1) * dayW, dayW)}
          {@const done = pct(p.done, p.total)}
          {@const blocked = p.status === 'blocked'}
          {@const label = `${done}%${blocked ? ` · ${statusLabel('blocked').toLowerCase()}` : ''}`}
          <!-- measured on the visible part: a bar starting before the range shows its label at the left edge -->
          {@const visStart = Math.max(left, 0)}
          {@const fits = left + w - visStart >= label.length * 7 + 16}
          <!-- white text only where the filled (dark) part lies under the whole label -->
          {@const inside = left + (w * done) / 100 - visStart >= Math.max(LABEL_MIN, label.length * 7 + 16)}
          <div class="flex h-9 items-center border-b border-zinc-100 dark:border-zinc-800/70">
            <a
              href="/projects/{p.id}"
              class="sticky left-0 z-10 flex h-full shrink-0 items-center gap-2 border-r border-zinc-200 bg-white pr-2 pl-8 hover:text-accent-700 dark:border-zinc-800 dark:bg-zinc-900 dark:hover:text-accent-400"
              style:width="{NAME_W}px"
              oncontextmenu={(ev) => projectMenu(ev, p)}
              title={p.name}>
              <EntityIcon type="project" size="xs" />
              <span class="min-w-0 flex-1 truncate">{p.name}</span>
            </a>
            <div class="relative h-full flex-1 overflow-hidden">
              {#if e >= from && s < to}
                <!-- bar: light customer color, filled part = progress, label at the start -->
                <div
                  role="button"
                  tabindex="-1"
                  class="group/bar absolute top-1.5 bottom-1.5 flex items-center overflow-hidden rounded-md text-xs font-semibold select-none
                    {editable ? (drag?.id === p.id ? 'cursor-grabbing' : 'cursor-grab') : 'cursor-pointer'}
                    {blocked ? 'ring-1 ring-red-500 ring-inset' : ''}
                    {!p.due_date ? 'border border-dashed border-zinc-400 dark:border-zinc-500' : ''}"
                  style:left="{left}px"
                  style:width="{w}px"
                  style:background-color={tint(c, 0.3)}
                  title="{p.name} · {statusLabel(p.status)} · {fmtDate(fromDay(s))}{p.due_date ? ` – ${fmtDate(fromDay(e))}` : ''} · {done}%"
                  data-testid="timeline-bar"
                  onpointerdown={(ev) => down(ev, p, 'move')}
                  onpointerup={() => up(p)}
                  oncontextmenu={(ev) => projectMenu(ev, p)}>
                  <span class="absolute inset-y-0 left-0" style:background-color={c} style:width="{done}%"></span>
                  <!-- bar starts before the shown range: keep the label at the visible edge -->
                  {#if fits}
                    <span
                      class="relative truncate px-2 tabular-nums {inside ? 'text-white [text-shadow:0_1px_2px_rgb(0_0_0/0.35)]' : 'text-zinc-900 dark:text-white'}"
                      style:margin-left={left < 0 ? `${-left}px` : undefined}
                      data-testid="timeline-progress">{label}</span>
                  {/if}
                  {#if editable}
                    <span class="absolute inset-y-0 left-0 w-2 cursor-ew-resize opacity-0 group-hover/bar:bg-black/10 group-hover/bar:opacity-100" onpointerdown={(ev) => down(ev, p, 'start')} onpointerup={() => up(p)} role="presentation"></span>
                    <span class="absolute inset-y-0 right-0 w-2 cursor-ew-resize opacity-0 group-hover/bar:bg-black/10 group-hover/bar:opacity-100" onpointerdown={(ev) => down(ev, p, 'end')} onpointerup={() => up(p)} role="presentation"></span>
                  {/if}
                </div>
                {#if !fits}
                  <!-- bar too short for its label: the label follows the bar -->
                  <span class="pointer-events-none absolute top-1/2 -translate-y-1/2 text-xs font-semibold whitespace-nowrap text-zinc-900 tabular-nums dark:text-white" style:left="{left + w + 6}px" data-testid="timeline-progress">{label}</span>
                {/if}
              {:else}
                <!-- outside the shown range: arrow towards it -->
                <span class="absolute top-1/2 -translate-y-1/2 text-xs text-zinc-600 dark:text-zinc-300 {s >= to ? 'right-2' : 'left-2'}">
                  {s >= to ? `${fmtDate(fromDay(s))} →` : `← ${fmtDate(fromDay(e))}`}
                </span>
              {/if}
            </div>
          </div>
        {/each}
      {/if}
    {/each}
  </div>
</div>
<p class="mt-2 text-xs text-zinc-400">{t(editable ? 'timeline.hintEdit' : 'timeline.hint')}</p>

{#if menu}
  {@const m = menu}
  <ProjectMenu project={m.project} customer={m.project.customer} x={m.x} y={m.y} onclose={() => (menu = null)} />
{/if}
