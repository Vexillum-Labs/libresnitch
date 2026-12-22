<script lang="ts">
  import type { Snippet } from "svelte";

  let { text, children }: { text: string; children: Snippet } = $props();

  let wrapEl: HTMLSpanElement | undefined = $state();
  let bubbleEl: HTMLSpanElement | undefined = $state();
  let visible = $state(false);

  function show() {
    visible = true;
    requestAnimationFrame(position);
  }

  function hide() {
    visible = false;
  }

  function position() {
    if (!wrapEl || !bubbleEl) return;
    const rect = wrapEl.getBoundingClientRect();
    const bRect = bubbleEl.getBoundingClientRect();

    let top = rect.top - bRect.height - 8;
    let left = rect.left + rect.width / 2 - bRect.width / 2;

    // Flip below if clipped at top
    if (top < 4) {
      top = rect.bottom + 8;
      bubbleEl.dataset.below = "true";
    } else {
      delete bubbleEl.dataset.below;
    }

    // Keep within viewport horizontally
    if (left < 4) left = 4;
    if (left + bRect.width > window.innerWidth - 4) {
      left = window.innerWidth - bRect.width - 4;
    }

    bubbleEl.style.top = `${top}px`;
    bubbleEl.style.left = `${left}px`;
  }
</script>

<span class="tooltip-wrap" bind:this={wrapEl} onmouseenter={show} onmouseleave={hide}>
  {@render children()}
</span>
{#if visible}
  <span class="tooltip-bubble" bind:this={bubbleEl}>{text}</span>
{/if}

<style>
  .tooltip-wrap {
    display: inline-flex;
    align-items: center;
    cursor: help;
  }

  :global(.tooltip-bubble) {
    position: fixed;
    background: #1e1e2e;
    border: 1px solid #45475a;
    color: #cdd6f4;
    padding: 6px 10px;
    border-radius: 6px;
    font-size: 0.72rem;
    font-weight: 400;
    line-height: 1.4;
    white-space: normal;
    width: max-content;
    max-width: 280px;
    z-index: 10000;
    pointer-events: none;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.5);
    animation: tooltip-fade 0.12s ease-out;
  }

  @keyframes tooltip-fade {
    from { opacity: 0; }
    to { opacity: 1; }
  }
</style>
