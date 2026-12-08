<script setup lang="ts">
/**
 * Decorative background: soft glows in shades of blue along the bottom of the
 * page, under its content. The login screen has them bright and slowly
 * drifting; still, the working pages have them half as bright and standing.
 */
const glows = [1, 2, 3, 4]
defineProps<{ still?: boolean }>()
</script>

<template>
  <div :class="['backdrop', { 'backdrop--still': still }]" aria-hidden="true">
    <div class="backdrop__glows">
      <div v-for="i in glows" :key="i" :class="['backdrop__glow', `backdrop__glow--${i}`]" />
    </div>
  </div>
</template>

<style scoped>
/* Colours of this background only: the accent blue with lighter and deeper shades of it. */
.backdrop {
  --glow-1: var(--acc);
  --glow-2: #5AC8FA;
  --glow-3: #3D5AFE;
  --glow-4: #7FD3FF;
  --glow-opacity: .85;
  /*
   * Part of the page, not fixed to the screen: iOS Safari draws nothing fixed
   * under its floating bottom bar. Exactly as tall as the page: any taller
   * and a page shorter than the screen scrolls, sliding its content under
   * the sticky bars. Below the page Safari paints its own strip anyway.
   */
  position: absolute;
  top: 0;
  right: 0;
  left: 0;
  height: 100%;
  overflow: hidden;
  pointer-events: none;
}

:root[data-theme='light'] .backdrop {
  --glow-opacity: .4;
}

/* Under the working pages: half as bright and standing still. */
.backdrop--still {
  --glow-opacity: .42;
  z-index: -1;
}

:root[data-theme='light'] .backdrop--still {
  --glow-opacity: .2;
}

.backdrop--still .backdrop__glow {
  animation: none;
}

/*
 * On desktop the working pages run longer than the screen, so their glow is
 * held to it. Phones keep it in the page, at its end, as the login screen
 * does: iOS Safari draws nothing fixed under its floating bottom bar.
 */
@media (min-width: 768px) {
  .backdrop--still {
    position: fixed;
    inset: 0;
    height: auto;
  }
}

/* The glows gather along the bottom edge and fade upwards, so the top of the page stays dark. */
.backdrop__glows {
  position: absolute;
  right: -15%;
  bottom: -42%;
  left: -15%;
  height: 70%;
  opacity: var(--glow-opacity);
}

/*
 * Each glow: a disc of one shade that fades out smoothly to its edge, soft
 * enough to need no blur, and drifts on its own loop by transform alone, so
 * the browser moves finished layers instead of redrawing them.
 */
.backdrop__glow {
  position: absolute;
  border-radius: 50%;
  background: radial-gradient(
    circle closest-side,
    color-mix(in srgb, var(--c) 78%, transparent) 0%,
    color-mix(in srgb, var(--c) 62%, transparent) 18%,
    color-mix(in srgb, var(--c) 40%, transparent) 40%,
    color-mix(in srgb, var(--c) 20%, transparent) 62%,
    color-mix(in srgb, var(--c) 7%, transparent) 82%,
    transparent 100%
  );
  animation: backdrop-drift ease-in-out infinite alternate;
  will-change: transform;
}

.backdrop__glow--1 {
  --c: var(--glow-1);
  bottom: 0;
  left: 4%;
  width: 60%;
  aspect-ratio: 1;
  animation-duration: 19s;
}

.backdrop__glow--2 {
  --c: var(--glow-2);
  right: 6%;
  bottom: 4%;
  width: 56%;
  aspect-ratio: 1;
  animation-duration: 23s;
  animation-delay: -7s;
}

.backdrop__glow--3 {
  --c: var(--glow-3);
  bottom: -10%;
  left: 30%;
  width: 50%;
  aspect-ratio: 1;
  animation-duration: 27s;
  animation-delay: -13s;
}

.backdrop__glow--4 {
  --c: var(--glow-4);
  bottom: 22%;
  left: 38%;
  width: 32%;
  aspect-ratio: 1;
  opacity: .7;
  animation-duration: 17s;
  animation-delay: -4s;
}

@keyframes backdrop-drift {
  0% {
    transform: translate3d(-6%, 4%, 0) scale(1);
  }
  50% {
    transform: translate3d(5%, -5%, 0) scale(1.12);
  }
  100% {
    transform: translate3d(8%, 3%, 0) scale(.94);
  }
}

/*
 * Under the bottom bar iOS Safari paints a strip of the page colour of its own,
 * about 40px high, that the page can't reach. On phones the glow fades out
 * into the page colour above it, along an S curve so no line shows where the
 * fade begins or ends, and sits higher to make up for the dark bottom.
 */
@media (max-width: 767px) {
  .backdrop {
    --fade: linear-gradient(
      to top,
      transparent 40px,
      rgb(0 0 0 / .02) 50px,
      rgb(0 0 0 / .08) 70px,
      rgb(0 0 0 / .2) 100px,
      rgb(0 0 0 / .38) 130px,
      rgb(0 0 0 / .58) 160px,
      rgb(0 0 0 / .78) 190px,
      rgb(0 0 0 / .92) 216px,
      #000 240px
    );
    mask-image: var(--fade);
  }

  .backdrop__glows {
    right: -60%;
    bottom: 4%;
    left: -60%;
    height: 70%;
  }
}

@media (prefers-reduced-motion: reduce) {
  .backdrop__glow {
    animation: none;
  }
}
</style>
