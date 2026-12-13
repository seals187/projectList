<script lang="ts">
  // Invisible date field over its parent (which is `relative`): a click
  // anywhere on the parent opens the browser's date picker. Chromium opens the
  // picker only from its calendar icon, invisible here, so the click calls
  // showPicker(). The only invisible date input (guard: seams.test.ts).
  let { value, onchange, label }: { value: string | null; onchange: (date: string | null) => void; label?: string } = $props();

  function open(e: MouseEvent) {
    try {
      (e.currentTarget as HTMLInputElement).showPicker();
    } catch {
      // older browser: the native click behaviour stays
    }
  }
</script>

<input type="date" class="absolute inset-0 cursor-pointer opacity-0" value={value ?? ''} onclick={open} onchange={(e) => onchange(e.currentTarget.value || null)} aria-label={label} />
