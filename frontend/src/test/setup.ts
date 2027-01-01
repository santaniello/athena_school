import '@testing-library/jest-dom/vitest'
import { afterEach } from 'vitest'
import { cleanup, configure } from '@testing-library/react'
import { setLabLanguage } from '../i18n'
import {
  installIntersectionObserverMock,
  resetIntersectionObserverMock,
} from './intersection-observer'

afterEach(() => {
  cleanup()
  // A test that switches the Architecture Lab language must not leak it.
  setLabLanguage('en')
  resetIntersectionObserverMock()
})

// jsdom does not implement IntersectionObserver, which the chat transcript's
// top sentinel uses to load earlier messages. See ./intersection-observer.
installIntersectionObserverMock()

// App's boot splash holds the initial view for a minimum of 1.4s (see
// App.tsx's MIN_SPLASH_MS) before any post-auth screen appears, which
// exceeds testing-library's default 1000ms findBy/waitFor budget. The budget is
// wall-clock time, so it also has to absorb CPU contention: the chat renders
// its history as a low-priority transition that takes ~350ms on a free core and
// grows with the load, and it crossed 3s when the suite shared the machine with
// the Go race tests. Like testTimeout in vite.config.ts (kept well above this),
// it is a ceiling for something genuinely stuck: a query that finds its element
// returns at once, so a generous value costs passing tests nothing.
configure({ asyncUtilTimeout: 15000 })

// jsdom does not implement the Pointer Events capture API or scrollIntoView,
// both of which Radix UI's Select relies on. Without these no-op polyfills,
// interacting with a Select in tests throws "hasPointerCapture is not a
// function" instead of exercising the component.
if (!Element.prototype.hasPointerCapture) {
  Element.prototype.hasPointerCapture = () => false
}
if (!Element.prototype.setPointerCapture) {
  Element.prototype.setPointerCapture = () => {}
}
if (!Element.prototype.releasePointerCapture) {
  Element.prototype.releasePointerCapture = () => {}
}
if (!Element.prototype.scrollIntoView) {
  Element.prototype.scrollIntoView = () => {}
}

// jsdom does not implement ResizeObserver, which react-resizable-panels
// (the sidebar/chat split in app-shell.tsx) uses to track panel dimensions.
// Without this no-op polyfill, mounting a ResizablePanelGroup throws instead
// of exercising the component.
if (!globalThis.ResizeObserver) {
  globalThis.ResizeObserver = class ResizeObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
}

// jsdom has no layout engine, so getBoundingClientRect() always returns a
// zero-size rect at (0, 0) for every element. react-resizable-panels hit-tests
// pointerdown events against panel/separator edges (to support grabbing near
// the divider, not just exactly on it) using those rects — with everything
// collapsed to the same point, every click anywhere in the app falsely counts
// as a divider grab, and the library calls preventDefault() on it, silently
// swallowing focus on inputs like the Settings name field. Moving panel and
// separator rects away from the origin keeps real clicks out of that false
// match.
const getBoundingClientRect = Element.prototype.getBoundingClientRect
Element.prototype.getBoundingClientRect = function (this: Element) {
  if (this.hasAttribute('data-panel') || this.hasAttribute('data-separator')) {
    return {
      x: 99999,
      y: 99999,
      left: 99999,
      top: 99999,
      right: 99999,
      bottom: 99999,
      width: 0,
      height: 0,
      toJSON() {},
    } as DOMRect
  }
  return getBoundingClientRect.call(this)
}

// jsdom does not implement layout for Range, which the find bar reads to
// centre the active match. A zero rect keeps it from throwing; a test that
// cares about the position mocks it.
if (!Range.prototype.getBoundingClientRect) {
  Range.prototype.getBoundingClientRect = () => new DOMRect()
}
