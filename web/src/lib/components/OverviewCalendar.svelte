<script lang="ts">
  // "Calendar" overview: month grid; a project is a bar in its customer's color
  // from its start date to its due date (only the due date without a start date),
  // across the days of each week row ("‹" / "›": it goes on in the week before /
  // after). A week shows up to MAX_LANES bars, "+N more" opens the row.
  // Writers drag a bar to another day: the whole period moves (a project from
  // "Without due date" gets the day as due date). The model is in schedule.ts.
  import { SvelteSet } from 'svelte/reactivity';
  import { canWrite } from '$lib/session.svelte';
  import { locale, t } from '$lib/i18n.svelte';
  import { statusDotCls, statusDotStyle, statusLabel } from '$lib/projectStatus';
  import { calendarDays, type OvCustomer, type OvProject } from '$lib/projectQuery';
  import { customerHex, legend, tint, weekBars } from '$lib/schedule';
  import { patchProject } from '$lib/projectActions';
  import { addMonths, dayOfMonth, fromDay, isoWeek, mondayOf, monthLabel, monthStart, toDay, weekday, weekdayNames } from '$lib/dates';
  import ProjectMenu from './ProjectMenu.svelte';
  import Icon from './Icon.svelte';
  import EntityIcon from './EntityIcon.svelte';

  let { groups, today }: { groups: OvCustomer[]; today: string } = $props();

  const MAX_LANES = 4;
  const todayDay = $derived(toDay(today));
  // svelte-ignore state_referenced_locally
  let month = $state(monthStart(toDay(today))); // first day of the shown month

  const projects = $derived(groups.flatMap((g) => g.projects));
  const undated = $derived(calendarDays(projects).undated);
  const colors = $derived(legend(projects));

  // the Mondays of the weeks that touch the month
  const weeks = $derived.by(() => {
    const out: number[] = [];
    for (let m = mondayOf(month); m < addMonths(month, 1); m += 7) out.push(m);
    return out;
  });
  const nextMonth = $derived(addMonths(month, 1));
  const expanded = new SvelteSet<number>(); // weeks showing all their bars

  // drag & drop: a project with a period moves as a whole (start and due date by the
  // same number of days), one without a start date or from "Without due date" gets the day as due date
  const editable = canWrite();
  let dragId = $state<number | null>(null);
  let dragFrom: number | null = null; // day under the pointer when the bar was picked up
  let overDay = $state<number | null>(null);
  function startDrag(e: DragEvent, id: number, from: number | null) {
    dragId = id;
    dragFrom = from;
    e.dataTransfer?.setData('text/plain', String(id));
  }
  // the day of a bar under the pointer (a bar spans several day columns)
  function barDay(e: DragEvent, monday: number, start: number, end: number) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const col = Math.min(end, start + Math.floor(((e.clientX - r.left) / r.width) * (end - start + 1)));
    return monday + Math.max(start, col);
  }
  function drop(e: DragEvent, day: number) {
    e.preventDefault();
    const id = dragId;
    const from = dragFrom;
    dragId = null;
    overDay = null;
    const p = projects.find((x) => x.id === id);
    if (!p) return;
    if (p.start_date && p.due_date && from !== null) {
      const delta = day - from;
      if (delta) patchProject(p.id, { start_date: fromDay(toDay(p.start_date) + delta), due_date: fromDay(toDay(p.due_date) + delta) });
    } else if (p.due_date !== fromDay(day)) patchProject(p.id, { due_date: fromDay(day) });
  }
  function dragOver(e: DragEvent, day: number) {
    if (dragId === null) return;
    e.preventDefault();
    overDay = day;
  }

  let menu = $state<{ project: OvProject; x: number; y: number } | null>(null);
  function projectMenu(e: MouseEvent, project: OvProject) {
    e.preventDefault();
    menu = { project, x: e.clientX, y: e.clientY };
  }
</script>

<div class="mb-2 flex flex-wrap items-center gap-2">
  <h2 class="min-w-44 text-base font-semibold capitalize">{monthLabel(month, locale())}</h2>
  <button type="button" class="btn-ghost px-1.5!" onclick={() => (month = addMonths(month, -1))} aria-label={t('calendar.prev')} title={t('calendar.prev')}>
    <Icon name="chevron" size={16} class="rotate-180" />
  </button>
  <button type="button" class="btn-ghost px-1.5!" onclick={() => (month = addMonths(month, 1))} aria-label={t('calendar.next')} title={t('calendar.next')}>
    <Icon name="chevron" size={16} />
  </button>
  <button type="button" class="btn-outline py-1!" onclick={() => (month = monthStart(todayDay))}>{t('calendar.today')}</button>
  <!-- legend: customer colors -->
  {#if colors.length}
    <ul class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs" data-testid="calendar-legend">
      {#each colors as c (c.id)}
        <li class="flex items-center gap-1.5"><span class="size-2.5 rounded-sm" style:background-color={c.color}></span>{c.name}</li>
      {/each}
    </ul>
  {/if}
</div>

<div class="overflow-x-auto">
  <div class="surface min-w-[48rem] overflow-hidden rounded-xl border border-zinc-200 dark:border-zinc-800">
    <!-- weekday row; first column: ISO calendar week -->
    <div class="grid grid-cols-[2.25rem_repeat(7,minmax(0,1fr))] border-b border-zinc-200 bg-zinc-50 text-xs font-semibold text-zinc-500 dark:border-zinc-800 dark:bg-zinc-900">
      <div class="border-r border-zinc-200 px-1 py-1 text-center text-[11px] text-zinc-400 dark:border-zinc-800" title={t('calendar.week')}>{t('calendar.weekShort')}</div>
      {#each weekdayNames(locale()) as w, i (i)}
        <div class="px-2 py-1">{w}</div>
      {/each}
    </div>

    {#each weeks as monday, wi (monday)}
      {@const bars = weekBars(projects, monday)}
      {@const lanes = bars.reduce((n, b) => Math.max(n, b.lane + 1), 0)}
      {@const open = expanded.has(monday)}
      {@const shownLanes = open ? lanes : Math.min(lanes, MAX_LANES)}
      {@const hidden = bars.filter((b) => b.lane >= shownLanes).length}
      <!-- one week: day cells in the background (number, drop target), bars in lanes above them -->
      <div
        class="grid grid-cols-[2.25rem_repeat(7,minmax(0,1fr))] {wi < weeks.length - 1 ? 'border-b border-zinc-200 dark:border-zinc-800' : ''}"
        style:grid-template-rows="1.75rem repeat({shownLanes}, 1.5rem) {hidden || open ? '1.25rem' : ''} minmax(0.75rem, 1fr)"
        style:min-height="6.5rem"
        data-testid="calendar-week-row">
        <div class="flex justify-center border-r border-zinc-200 bg-zinc-50 pt-1.5 text-[11px] font-medium text-zinc-400 tabular-nums dark:border-zinc-800 dark:bg-zinc-900" style:grid-row="1 / -1" style:grid-column="1" title="{t('calendar.week')} {isoWeek(monday)}" data-testid="calendar-week">
          {isoWeek(monday)}
        </div>
        {#each Array.from({ length: 7 }, (_, i) => monday + i) as d, i (d)}
          {@const inMonth = d >= month && d < nextMonth}
          <div
            role="group"
            aria-label={fromDay(d)}
            class="border-zinc-200 dark:border-zinc-800 {i < 6 ? 'border-r' : ''}
              {d === todayDay
              ? 'bg-accent-50 dark:bg-accent-950/40'
              : inMonth /* fixed colors: the background-image rules (app.css, main.has-bg) must not override them */
                ? weekday(d) >= 5
                  ? 'bg-[#fafafa] dark:bg-[#232327]'
                  : 'bg-[#ffffff] dark:bg-[#2a2a2e]'
                : 'bg-[#f0f0f2] dark:bg-[#141416]'}
              {overDay === d ? 'bg-accent-100! dark:bg-accent-900/50!' : ''}"
            style:grid-row="1 / -1"
            style:grid-column={i + 2}
            ondragover={(e) => dragOver(e, d)}
            ondragleave={() => overDay === d && (overDay = null)}
            ondrop={(e) => drop(e, d)}>
            <p class="flex justify-end p-1">
              <span
                class="flex size-5 items-center justify-center rounded-full text-[11px] tabular-nums
                  {d === todayDay ? 'bg-accent-600 font-semibold text-white' : inMonth ? 'font-medium text-zinc-700 dark:text-zinc-100' : 'text-zinc-400 dark:text-zinc-600'}">
                {dayOfMonth(d)}
              </span>
            </p>
          </div>
        {/each}
        {#each bars.filter((b) => b.lane < shownLanes) as b (b.project.id)}
          {@const p = b.project}
          {@const c = customerHex(p.customer)}
          {@const blocked = p.status === 'blocked'}
          <a
            href="/projects/{p.id}"
            draggable={editable}
            ondragstart={(e) => startDrag(e, p.id, barDay(e, monday, b.start, b.end))}
            ondragend={() => {
              dragId = null;
              overDay = null;
            }}
            ondragover={(e) => dragOver(e, barDay(e, monday, b.start, b.end))}
            ondrop={(e) => drop(e, barDay(e, monday, b.start, b.end))}
            oncontextmenu={(e) => projectMenu(e, p)}
            title="{p.customer.name} · {p.name} · {statusLabel(p.status)}"
            class="z-[1] mx-1 my-px flex min-w-0 items-center gap-1 rounded px-1.5 text-xs text-zinc-800 hover:brightness-95 dark:text-zinc-100
              {b.fromBefore ? '' : 'border-l-[3px]'} {blocked ? 'ring-1 ring-red-500 ring-inset' : ''} {dragId === p.id ? 'opacity-50' : ''}"
            style:grid-row={b.lane + 2}
            style:grid-column="{b.start + 2} / {b.end + 3}"
            style:background-color={tint(c, 0.2)}
            style:border-left-color={c}
            data-testid="calendar-bar">
            {#if b.fromBefore}<span class="text-zinc-400" aria-hidden="true">‹</span>{/if}
            <span class="min-w-0 truncate font-medium">{p.name}</span>
            {#if blocked}<span class="shrink-0 text-[10px] font-bold text-red-600 uppercase dark:text-red-400">{statusLabel('blocked')}</span>{/if}
            {#if b.toAfter}<span class="ml-auto shrink-0 text-zinc-400" aria-hidden="true">›</span>{/if}
          </a>
        {/each}
        {#if hidden || open}
          <button
            type="button"
            class="z-[1] mx-1 justify-self-start text-[11px] font-medium text-accent-700 hover:underline dark:text-accent-400"
            style:grid-row={shownLanes + 2}
            style:grid-column="2 / span 2"
            onclick={() => (open ? expanded.delete(monday) : expanded.add(monday))}
            data-testid="calendar-more">
            {open ? t('calendar.less') : t('calendar.more', { n: hidden })}
          </button>
        {/if}
      </div>
    {/each}
  </div>
</div>

{#if undated.length}
  <section class="mt-3">
    <h3 class="section-label mb-2">{t('calendar.undated', { n: undated.length })}</h3>
    <div class="flex flex-wrap gap-1.5">
      {#each undated as p (p.id)}
        <a
          href="/projects/{p.id}"
          draggable={editable}
          ondragstart={(e) => startDrag(e, p.id, null)}
          ondragend={() => {
            dragId = null;
            overDay = null;
          }}
          oncontextmenu={(e) => projectMenu(e, p)}
          class="flex items-center gap-1.5 rounded-md border border-zinc-200 bg-white px-2 py-1 text-xs hover:shadow-sm dark:border-zinc-800 dark:bg-zinc-900">
          <span class="size-2 shrink-0 rounded-full {statusDotCls(p.status)}" style={statusDotStyle(p.status)}></span>
          <EntityIcon type="customer" size="xxs" />
          <span class="font-medium">{p.name}</span>
        </a>
      {/each}
    </div>
    {#if editable}<p class="mt-2 text-xs text-zinc-400">{t('calendar.dragHint')}</p>{/if}
  </section>
{/if}

{#if menu}
  {@const m = menu}
  <ProjectMenu project={m.project} customer={m.project.customer} x={m.x} y={m.y} onclose={() => (menu = null)} />
{/if}
