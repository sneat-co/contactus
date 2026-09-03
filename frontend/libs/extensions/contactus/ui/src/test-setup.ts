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
  // Kept identical to the runtime lib's test-setup.ts: the two files had
  // drifted, with this one mirroring onto globalThis only inside the `if`.
  //
  // NOTE: this mirroring is NOT what fixes #83 -- see the afterEach at the
  // bottom of this file for that, and why an assignment here cannot help.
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
// #83: "all tests passed" followed by exit code 1.
//
// Ionic/Stencil renders an <ion-icon>'s svgContent asynchronously: the setter
// resolves a promise chain that ends in Stencil's raf(), i.e. a bare
// `requestAnimationFrame(...)` identifier lookup. Nothing in the spec awaits
// that chain, so it can still be queued when the test FILE ends.
//
// Vitest's jsdom environment then tears down, and its teardown is
// unconditional (vitest/dist/chunks -- populateGlobal installs every window key
// as an accessor on globalThis, and teardown does
// `keys.forEach((key) => delete global[key])`). So once the file is over,
// `requestAnimationFrame` is not merely a different function -- the global is
// GONE. The queued render then resolves into that world and throws
//
//     ReferenceError: requestAnimationFrame is not defined
//       at Object.raf (@ionic/core@9.0.1/components/p-1sJ0ZDPe.js)
//
// as an unhandled rejection, after every test has already reported green.
// Measured on this repo before the fix: 3 failures in 10 consecutive runs of
// `nx run-many -t test --projects=ext-contactus-ui`, each one
// "Test Files 61 passed / Tests 331 passed / Errors 1 error", exit 1.
//
// Why assigning requestAnimationFrame in the setup above cannot fix it: the
// teardown deletes the key whatever it currently holds, so no value installed
// before or during the test survives the file boundary. The only durable fix is
// to not leave the work pending -- drain the queue here, while the environment
// (and its requestAnimationFrame) still exists, by interleaving macrotask and
// animation-frame turns until Stencil's promise -> raf -> render chain settles.
//
// #91 shipped this as three plain setTimeout turns. That was enough for the ui
// lib but NOT for the runtime lib, where a run still failed from
// member-documents-page.component.spec.ts with the same rejection: a run of
// setTimeout turns can return while a raf callback is still queued. Hence the
// interleave. This is a mitigation with a bound, not a proof -- see the PR body.
//
// CORRECTION to what #91 said here. That comment claimed
// `dangerouslyIgnoreUnhandledErrors: true` in vite.config.mts "does not cover
// this because the rejection surfaces after teardown". The real reason is
// simpler: the option was never in effect at all. It is a ROOT-ONLY option --
// vitest 4.1.11 lists it in the `NonProjectOptions` union
// (vitest/dist/chunks/reporters.d.*.d.ts), and the exit-code check reads it off
// the root config (`if (errors.length && !this.config.dangerouslyIgnoreUnhandledErrors)
// process.exitCode = 1`). frontend/vitest.config.ts declares every lib's
// vite.config.mts as a PROJECT, so the flag sitting in a project config is
// inert.
//
// Measured, not assumed: with the flag PRESENT, the runtime lib's suite still
// failed on two unhandled errors ("Errors 2 errors", NX target failed) -- it
// suppressed nothing. With those errors fixed and the flag DELETED, both libs
// are green. It has now been removed from both lib configs rather than left to
// look like a safety net that was doing something. Wanting it to work would be
// the wrong instinct anyway: it hides the symptom instead of finishing the work.
//
// The fake-timer guard mirrors the runtime lib's, where it is load-bearing (see
// the long note there). This lib has no fake-timer spec today; the guard is
// here so adding one cannot silently convert this hook into a 10s timeout.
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
