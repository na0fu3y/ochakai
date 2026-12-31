// The frame's two ways to move: the menu, which is the places to be, and
// the column, which is what the place on screen is walked by — the tree,
// the review queues, or the conversations with the agent.

import { $ } from './dom.js';

const shell = $('#shell');
const menu = $('#menu');
const toggle = $('#side-toggle');

// The menu lies over the page at every width. showModal() keeps the
// keyboard inside and closes on Escape, and closing gives the focus back
// to the button that opened it.
$('#menu-open').addEventListener('click', () => menu.showModal());
$('#menu-close').addEventListener('click', () => menu.close());
// A press on the shade reaches the dialog itself, as one on the menu's own
// ground does. A link to the page
// already on screen moves nothing, so the router does not hear of it; one
// that did something here instead (tree.js) leaves the menu open to show it.
menu.addEventListener('click', e => {
  if ((e.target === menu && e.clientX >= menu.offsetWidth) || (e.target.closest('a') && !e.defaultPrevented)) menu.close();
});

// leaveMenu puts the menu away when what was asked for in it is on the page.
export function leaveMenu() {
  menu.close();
}

// Where there is no room for a column, what would be in it stands in the
// menu under the places: a phone has one thing to open, not two.
const wide = matchMedia('(min-width: 52.5em)');
const settle = () => (wide.matches ? $('#sidebar') : menu).append($('#side-body'));
wide.addEventListener('change', settle);
settle();

// The collapsed choice persists per browser. The button stays where it
// was, at the head of the strip that is left.
const sayOpen = () => toggle.setAttribute('aria-expanded', String(!shell.classList.contains('side-collapsed')));
if (localStorage.getItem('ochakai.sidebar') === 'collapsed') shell.classList.add('side-collapsed');
sayOpen();
toggle.addEventListener('click', () => {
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

// showSection marks the place on screen, names the column after it and
// shows what it is walked by.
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
    if (on) $('#side-name').textContent = a.querySelector('.name').textContent;
  });
  $('#side-tree').hidden = route !== 'home';
  $('#side-view').replaceChildren(); // its view writes it again
}
