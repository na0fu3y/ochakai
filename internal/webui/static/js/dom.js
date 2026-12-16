// The document, for the modules that touch it.

export const $ = s => document.querySelector(s);
export const view = $('#view');

// What a panel shows while its answer is on the way: three bars the
// shape of the rows that will replace them, so the page does not jump
// when they arrive and reads as coming rather than empty. It was an
// ellipsis centred in the panel — the same element an empty listing
// uses, so loading and "there is nothing here" looked alike. The bars
// appear only after a moment (app.css), so a fast answer flashes nothing.
export const LOADING = '<div class="loading" role="status" aria-label="読み込み中"><span></span><span></span><span></span></div>';
