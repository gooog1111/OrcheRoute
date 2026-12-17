"use client";

import { useLayoutEffect, useRef } from "react";
import { androidBackEvent, createAndroidBackStack } from "../lib/android-back.mjs";

const stack = createAndroidBackStack();
let subscribers = 0;
const onBack = (event: Event) => {
  if (stack.handle()) event.preventDefault();
};
const onEscape = (event: KeyboardEvent) => {
  if (event.key === "Escape" && stack.handle()) {
    event.preventDefault();
    event.stopPropagation();
  }
};

export function useAndroidBack(active: boolean, priority: number, close: () => void) {
  const callback = useRef(close);
  useLayoutEffect(() => { callback.current = close; }, [close]);
  useLayoutEffect(() => {
    if (!active) return;
    const unregister = stack.register(priority, () => callback.current());
    if (++subscribers === 1) {
      window.addEventListener(androidBackEvent, onBack);
      window.addEventListener("keydown", onEscape, true);
    }
    return () => {
      unregister();
      if (--subscribers === 0) {
        window.removeEventListener(androidBackEvent, onBack);
        window.removeEventListener("keydown", onEscape, true);
      }
    };
  }, [active, priority]);
}
