// Boot: the chrome that belongs to no view, then the first render.

import { markPosture } from './api.js';
import { initCopyButtons } from './clipboard.js';
import { $ } from './dom.js';
import { initHeld } from './held.js';
import { initPalette } from './palette.js';
import { refreshQueues } from './queues.js';
import { route } from './router.js';
import { refreshTree } from './tree.js';
import { markAccessTab } from './views/access.js';

// The tree is a column where there is room for one, and a drawer over the
// page where there is not. The button in the top bar opens either and
// closes the column. The drawer lies over that button, so a press on the
// shade closes it, or Escape, or following a link in it (router.js).
export const sideDetails = $('#side-details');
const wide = matchMedia('(min-width: 52.5em)');
const sideToggle = $('#side-toggle');
sideDetails.open = wide.matches;
wide.addEventListener('change', e => { sideDetails.open = e.matches; });

// As a column, the collapsed choice persists per browser. A drawer is
// closed on every page.
export const shell = $('#shell');
if (localStorage.getItem('ochakai.sidebar') === 'collapsed') shell.classList.add('side-collapsed');
const sayExpanded = () => sideToggle.setAttribute('aria-expanded',
  String(wide.matches ? !shell.classList.contains('side-collapsed') : sideDetails.open));
sideDetails.addEventListener('toggle', sayExpanded);
sayExpanded();
const closeDrawer = () => {
  if (wide.matches || !sideDetails.open) return;
  sideDetails.open = false;
  sideToggle.focus();
};
shell.addEventListener('click', e => { if (e.target === shell) closeDrawer(); }); // the shade
document.addEventListener('keydown', e => { if (e.key === 'Escape') closeDrawer(); });
sideToggle.addEventListener('click', () => {
  if (!wide.matches) {
    sideDetails.open = !sideDetails.open;
    // A drawer lies over the page, so the keyboard goes into it.
    if (sideDetails.open) $('#side-details a')?.focus();
    return;
  }
  const collapsed = shell.classList.toggle('side-collapsed');
  localStorage.setItem('ochakai.sidebar', collapsed ? 'collapsed' : 'open');
  sayExpanded();
});

// The divider drags: the raw pointer x is the width, and app.css clamps
// it where it is used, so nothing here needs to know the bounds. The
// width persists per browser like the collapsed choice; double-click
// forgets it, which is the default width again.
const sideResize = $('#side-resize');
const storedW = localStorage.getItem('ochakai.sidebar-width');
if (storedW) shell.style.setProperty('--side-w', storedW);
sideResize.addEventListener('pointerdown', e => {
  e.preventDefault(); // a drag, not a text selection
  sideResize.setPointerCapture(e.pointerId);
  sideResize.classList.add('dragging');
});
sideResize.addEventListener('pointermove', e => {
  if (!sideResize.hasPointerCapture(e.pointerId)) return;
  shell.style.setProperty('--side-w', `${e.clientX}px`);
});
// lostpointercapture covers both the release and a cancelled drag.
sideResize.addEventListener('lostpointercapture', () => {
  sideResize.classList.remove('dragging');
  const w = shell.style.getPropertyValue('--side-w');
  if (w) localStorage.setItem('ochakai.sidebar-width', w);
});
sideResize.addEventListener('dblclick', () => {
  shell.style.removeProperty('--side-w');
  localStorage.removeItem('ochakai.sidebar-width');
});

refreshTree();
refreshQueues();
markAccessTab();
initPalette();
initCopyButtons();
initHeld();
// The first view waits for the deployment's answer about itself. A view
// reads what the deployment can do when it draws — whether it names a
// billing project, an OAuth client, an agent — and one drawn before the
// answer arrived asked for a billing project the deployment had already
// named (the seed view on a reload of #/seed, 2026-09-25). markPosture
// never rejects, and later views are drawn long after it resolved.
markPosture().then(route);
