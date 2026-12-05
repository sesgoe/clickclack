export type EnterKeyCheck = {
  key: string;
  shiftKey: boolean;
  isComposing?: boolean;
  keyCode?: number;
  coarsePointer: boolean;
  mouseActive: boolean;
};

export function isCoarsePointerDevice(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return false;
  }
  return window.matchMedia("(pointer: coarse)").matches;
}

export function isTouchNewlineMode(mouseActive: boolean): boolean {
  return isCoarsePointerDevice() && !mouseActive;
}

export function shouldEnterSend(params: EnterKeyCheck): boolean {
  if (params.key !== "Enter" || params.shiftKey) return false;
  if (params.isComposing || params.keyCode === 229) return false;
  if (params.coarsePointer && !params.mouseActive) return false;
  return true;
}

export function shouldComposerEnterSend(event: KeyboardEvent, mouseActive: boolean): boolean {
  return shouldEnterSend({
    key: event.key,
    shiftKey: event.shiftKey,
    isComposing: event.isComposing,
    keyCode: event.keyCode,
    coarsePointer: isCoarsePointerDevice(),
    mouseActive,
  });
}
