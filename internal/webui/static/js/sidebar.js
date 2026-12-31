// The one sidebar, on every page: the three places to be, and under them
// what the place on screen is walked by — the tree, the review queues, or
// the conversations with the agent.

import { $ } from './dom.js';

// It is a column where there is room for one, and a drawer over the page
// where there is not. The button at the head of the top bar opens and
// closes either; the drawer lies under the bar, so the button stays where
// it was pressed. Escape, a press on the shade and going somewhere close
// the drawer too.
const shell = $('#shell');
const wide = matchMedia('(min-width: 52.5em)');
const toggle = $('#side-toggle');

// As a column, the collapsed choice persists per browser. A drawer is
// closed on every page.
if (localStorage.getItem('ochakai.sidebar') === 'collapsed') shell.classList.add('side-collapsed');
const isOpen = () => (wide.matches ? !shell.classList.contains('side-collapsed') : shell.classList.contains('side-open'));
const sayOpen = () => toggle.setAttribute('aria-expanded', String(isOpen()));
wide.addEventListener('change', sayOpen);
sayOpen();

function setDrawer(on) {
  shell.classList.toggle('side-open', on);
  sayOpen();
}

// closeDrawer puts the drawer away, and answers whether there was one.
export function closeDrawer() {
  const was = !wide.matches && isOpen();
  setDrawer(false);
  return was;
}
const dismiss = () => { if (closeDrawer()) toggle.focus(); };
shell.addEventListener('click', e => { if (e.target === shell) dismiss(); }); // the shade
document.addEventListener('keydown', e => { if (e.key === 'Escape') dismiss(); });
// A link to the page already on screen moves nothing, so the router does
// not hear of it. One that did something here instead (tree.js) leaves the
// drawer open to show it.
$('#sidebar').addEventListener('click', e => { if (e.target.closest('a') && !e.defaultPrevented) closeDrawer(); });
toggle.addEventListener('click', () => {
  if (!wide.matches) {
    setDrawer(!isOpen());
    // A drawer lies over the page, so the keyboard goes into it.
    if (isOpen()) $('#sections .active').focus();
    return;
  }
  const collapsed = shell.classList.toggle('side-collapsed');
  localStorage.setItem('ochakai.sidebar', collapsed ? 'collapsed' : 'open');
  sayOpen();
});

// The divider drags: the raw pointer x is the width, and app.css clamps
// it where it is used, so nothing here needs to know the bounds. The
// width persists per browser like the collapsed choice; double-click
// forgets it, which is the default width again.
const resize = $('#side-resize');
const storedW = localStorage.getItem('ochakai.sidebar-width');
if (storedW) shell.style.setProperty('--side-w', storedW);
resize.addEventListener('pointerdown', e => {
  e.preventDefault(); // a drag, not a text selection
  resize.setPointerCapture(e.pointerId);
  resize.classList.add('dragging');
});
resize.addEventListener('pointermove', e => {
  if (!resize.hasPointerCapture(e.pointerId)) return;
  shell.style.setProperty('--side-w', `${e.clientX}px`);
});
// lostpointercapture covers both the release and a cancelled drag.
resize.addEventListener('lostpointercapture', () => {
  resize.classList.remove('dragging');
  const w = shell.style.getPropertyValue('--side-w');
  if (w) localStorage.setItem('ochakai.sidebar-width', w);
});
resize.addEventListener('dblclick', () => {
  shell.style.removeProperty('--side-w');
  localStorage.removeItem('ochakai.sidebar-width');
});

// showSection marks the place on screen and shows what it is walked by.
// here is whether the page is the one the row leads to, rather than one
// further in.
export function showSection(route, here) {
  // aria-current beside the class: the ground says "you are here" to a
  // reader who can see it, and nothing said it to one who cannot.
  document.querySelectorAll('#sections a').forEach(a => {
    const on = a.dataset.route === route;
    a.classList.toggle('active', on);
    if (on) a.setAttribute('aria-current', here ? 'page' : 'true');
    else a.removeAttribute('aria-current');
  });
  $('#side-tree').hidden = route !== 'home';
  $('#side-view').replaceChildren(); // its view writes it again
}
