<script lang="ts">
  import type { Snippet } from "svelte";

  let { text, children }: { text: string; children: Snippet } = $props();
</script>

<span class="tooltip-wrap">
  {@render children()}
  <span class="tooltip-bubble">{text}</span>
</span>

<style>
  .tooltip-wrap {
    position: relative;
    display: inline-flex;
    align-items: center;
    cursor: help;
  }

  .tooltip-bubble {
    visibility: hidden;
    opacity: 0;
    position: absolute;
    bottom: calc(100% + 6px);
    left: 50%;
    transform: translateX(-50%);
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
    max-width: 260px;
    z-index: 1000;
    pointer-events: none;
    transition: opacity 0.15s, visibility 0.15s;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.4);
  }

  .tooltip-bubble::after {
    content: "";
    position: absolute;
    top: 100%;
    left: 50%;
    transform: translateX(-50%);
    border: 5px solid transparent;
    border-top-color: #45475a;
  }

  .tooltip-wrap:hover .tooltip-bubble {
    visibility: visible;
    opacity: 1;
  }
</style>
