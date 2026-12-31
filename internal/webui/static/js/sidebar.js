// The one sidebar, on every page: the three places to be, and under them
// what the place on screen is walked by — the tree, the review queues, or
// the conversations with the agent.

import { $ } from './dom.js';

const shell = $('#shell');

// Where there is room it is a column, and the button at its head folds it
// to a strip with the places' icons. The button stays where it was, and
// the choice persists per browser.
const wide = matchMedia('(min-width: 52.5em)');
const toggle = $('#side-toggle');
let folded = localStorage.getItem('ochakai.sidebar') === 'collapsed';
function fold() {
  shell.classList.toggle('side-collapsed', folded && wide.matches);
  toggle.setAttribute('aria-expanded', String(!folded));
}
fold();
toggle.addEventListener('click', () => {
  folded = !folded;
  localStorage.setItem('ochakai.sidebar', folded ? 'collapsed' : 'open');
  fold();
});

// Where there is not, it is a drawer over the page, closed on every page.
// The button in the top bar opens and closes it; the drawer lies under the
// bar, so the button stays where it was pressed. Escape, a press on the
// shade and going somewhere close it too.
const opener = $('#side-open');
const isOpen = () => shell.classList.contains('side-open');
function setDrawer(on) {
  shell.classList.toggle('side-open', on);
  opener.setAttribute('aria-expanded', String(on));
}
opener.addEventListener('click', () => {
  setDrawer(!isOpen());
  // A drawer lies over the page, so the keyboard goes into it.
  if (isOpen()) $('#sections .active').focus();
});
wide.addEventListener('change', () => { setDrawer(false); fold(); });

// closeDrawer puts the drawer away when what was asked for in it is on
// the page.
export function closeDrawer() {
  setDrawer(false);
}
const dismiss = () => { if (isOpen()) { setDrawer(false); opener.focus(); } };
shell.addEventListener('click', e => { if (e.target === shell) dismiss(); }); // the shade
document.addEventListener('keydown', e => { if (e.key === 'Escape') dismiss(); });
// A link to the page already on screen moves nothing, so the router does
// not hear of it. One that did something here instead (tree.js) leaves the
// drawer open to show it.
$('#sidebar').addEventListener('click', e => { if (e.target.closest('a') && !e.defaultPrevented) closeDrawer(); });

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
