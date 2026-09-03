// Self-contained Vitest setup for the contactus extension libs.
//
// In sneat-libs these specs run via `@nx/vitest:test` against a shared
// `@sneat/core/testing` harness. That subpath is not part of the published
// `@sneat/core` package, so on extraction we inline the parts the specs need:
//  1. initialise the Angular testing environment (TestBed) via Analog's
//     setup-testbed (zoneless, no zone.js runtime), and
//  2. install the jsdom shims that stop Ionic/Stencil from throwing on asset
//     loading (`URL`, `matchMedia`, `CSSStyleSheet`, `document.baseURI`).
// The specs supply their own service mocks via `TestBed.configureTestingModule`,
// so no global Sneat provider mocks are required here.
// No `waitForAsync`, no `fakeAsync`, no `tick()` — specs use plain `async` and
// `await fixture.whenStable()` to settle change detection.
/* eslint-disable @typescript-eslint/no-explicit-any */
import { setupTestBed } from '@analogjs/vitest-angular/setup-testbed';

setupTestBed({ zoneless: true });

if (typeof window !== 'undefined') {
  const OriginalURL = (window as any).URL;
  (window as any).URL = class extends OriginalURL {
    constructor(url: string, base?: string | URL) {
      try {
        super(url, base);
      } catch {
        try {
          super(url, 'http://localhost/');
        } catch {
          super(
            url.startsWith('/')
              ? `http://localhost${url}`
              : 'http://localhost/',
          );
        }
      }
    }
  };

  if ((window as any).document) {
    Object.defineProperty((window as any).document, 'baseURI', {
      get: () => 'http://localhost/',
      configurable: true,
    });
    if ((window as any).document.dir === undefined) {
      (window as any).document.dir = '';
    }
  }

  if (!window.matchMedia) {
    Object.defineProperty(window, 'matchMedia', {
      writable: true,
      value: (query: string) => ({
        matches: false,
        media: query,
        onchange: null,
        addListener: () => undefined,
        removeListener: () => undefined,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
        dispatchEvent: () => false,
      }),
    });
  }

  if (!window.requestAnimationFrame) {
    window.requestAnimationFrame = (callback: FrameRequestCallback) =>
      setTimeout(() => callback(Date.now()), 0) as unknown as number;
  }
  if (!window.cancelAnimationFrame) {
    window.cancelAnimationFrame = (handle: number) => clearTimeout(handle);
  }
  // jsdom can expose these on `window` without installing browser globals.
  // Ionic calls the global functions directly, so always mirror both values.
  globalThis.requestAnimationFrame = window.requestAnimationFrame.bind(window);
  globalThis.cancelAnimationFrame = window.cancelAnimationFrame.bind(window);

  if (!(window as any).CSSStyleSheet) {
    (window as any).CSSStyleSheet = class {
      replaceSync() {
        /* ignore */
      }
      replace() {
        return Promise.resolve();
      }
    };
  } else {
    (window as any).CSSStyleSheet.prototype.replaceSync = function () {
      /* ignore */
    };
    (window as any).CSSStyleSheet.prototype.replace = function () {
      return Promise.resolve();
    };
  }

  if (!(window as any).CSS) {
    (window as any).CSS = { supports: () => false };
  }
}

// ---------------------------------------------------------------------------
// #83, second half: the same drain the ui lib got in #91.
//
// This lib has the same exposure -- it renders Ionic components (ion-icon and
// friends) whose svgContent setter resolves a promise chain ending in Stencil's
// raf(), a bare `requestAnimationFrame` identifier lookup that nothing awaits.
// If that work is still queued when the test FILE ends, vitest's jsdom teardown
// has already deleted the global (populateGlobal installs every window key as
// an accessor on globalThis; teardown is `keys.forEach((k) => delete global[k])`),
// so the render resolves into a world without it and throws
//
//     ReferenceError: requestAnimationFrame is not defined
//       at Object.raf (@ionic/core@9.0.1/components/p-1sJ0ZDPe.js)
//
// as an unhandled rejection -- after every test has already reported green.
// The ui lib is where it was caught, but nothing about the race is specific to
// it, so leaving this lib undrained just meant we had not yet been unlucky.
//
// WHY afterEach AND NOT afterAll. The race itself is only about FILE teardown,
// so a single afterAll would be enough to close it, and cheaper. afterEach is
// kept anyway, for two reasons:
//   1. It is what #91 shipped and measured in the ui lib (0 failures in 12 runs
//      against 3 in 10 before, plus the reviewer's 0/4 vs 3/5). Switching the
//      two libs to different hooks would fork the thing under test and throw
//      that evidence away for a saving we did not need.
//   2. Angular's TestBed destroys each fixture between tests. Draining per test
//      keeps a render queued by test N from resolving against a destroyed
//      fixture during test N+1, which is a different failure with the same
//      root cause. afterAll would let that queue build for a whole file.
// Measured, this lib, single worker: afterEach 55.44s / 54.76s, afterAll
// 54.76s / 54.41s -- about half a second on ~55s, under 1% and inside run-to-run
// noise. Nothing to buy by switching, so the safer hook wins.
//
// THE FAKE-TIMER GUARD IS LOAD-BEARING HERE. This lib has a spec that installs
// fake timers (new-member-form.component.spec.ts, "clears the submitting flag
// 1s after a create error"). Under fake timers `setTimeout` never fires on its
// own, so an unguarded drain awaits a promise that can never settle and the
// hook dies with "Hook timed out in 10000ms" -- turning a flake fix into a hard
// failure. When timers are faked there is also nothing to drain: the queued
// Stencil work cannot advance without the test driving the clock, and the spec
// that faked them restores real timers before the file ends.
afterEach(async () => {
  if (vi.isFakeTimers()) {
    return;
  }
  // Interleave macrotask and animation-frame turns: Stencil's chain is
  // promise -> raf -> render, so a run of plain setTimeout turns can return
  // while a raf callback is still queued. Bounded, so a component that
  // re-schedules forever cannot hang the hook.
  for (let i = 0; i < 5; i++) {
    await new Promise<void>((resolve) => setTimeout(resolve, 0));
    await new Promise<void>((resolve) => {
      if (typeof requestAnimationFrame === 'function') {
        requestAnimationFrame(() => resolve());
      } else {
        resolve();
      }
    });
  }
});
