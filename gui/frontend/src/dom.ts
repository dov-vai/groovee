// Small typed DOM helpers shared across modules.

/** $ returns the element with the given id, throwing if it's missing. */
export function $<T extends HTMLElement = HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (!node) throw new Error(`missing #${id}`);
  return node as T;
}

/** el builds a detached element from an HTML string (its first child). */
export function el(html: string): HTMLElement {
  const t = document.createElement("template");
  t.innerHTML = html.trim();
  return t.content.firstElementChild as HTMLElement;
}

export const inputVal = (id: string) => $<HTMLInputElement>(id).value.trim();
export const inputNum = (id: string) =>
  parseFloat($<HTMLInputElement>(id).value);
export const inputInt = (id: string) =>
  parseInt($<HTMLInputElement>(id).value, 10);
export const inputChecked = (id: string) => $<HTMLInputElement>(id).checked;
