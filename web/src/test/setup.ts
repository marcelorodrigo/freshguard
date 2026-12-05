/*
  jsdom implements neither the top layer nor layout, and the ui-sdk popups
  (dialogs, menus, comboboxes) rely on both. `@ui-sdk/vue/docs/testing` lists
  these stubs; they belong in one setup file so a component test never has to
  know which parts open a popup.
*/
Object.assign(HTMLElement.prototype, {
  showPopover: () => {},
  hidePopover: () => {},
});

Object.assign(Element.prototype, {
  getAnimations: () => [],
  scrollIntoView: () => {},
  checkVisibility: () => true,
  getClientRects: () => [] as unknown as DOMRectList,
});

Object.assign(document, {
  elementFromPoint: () => null,
  elementsFromPoint: () => [],
});

globalThis.ResizeObserver ??= class {
  observe(): void {}
  unobserve(): void {}
  disconnect(): void {}
} as unknown as typeof ResizeObserver;

document.head.append(
  Object.assign(document.createElement('style'), {
    textContent: '[popover] { display: block !important }',
  }),
);
