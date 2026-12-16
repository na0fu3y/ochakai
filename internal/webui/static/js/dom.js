// The document, for the modules that touch it.

export const $ = s => document.querySelector(s);
export const view = $('#view');

// Loading placeholder: three grey bars shaped like the rows that will
// replace them, so the layout doesn't jump and loading doesn't look like
// an empty list (both used to be a centred "…"). app.css delays it by
// 300ms so fast responses don't flash it.
export const LOADING = '<div class="loading" role="status" aria-label="読み込み中"><span></span><span></span><span></span></div>';
