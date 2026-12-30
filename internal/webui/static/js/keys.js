// A single letter as a command: only while nobody is typing one.

export function pressed(e) {
  if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.isComposing) return '';
  if (e.target.closest?.('input, textarea, select, [contenteditable]')) return '';
  if (document.querySelector('dialog[open]')) return '';
  return e.key.toLowerCase();
}
