// The bar at the top of a directory and of a concept: where it is, and at
// the right end what can be done with it. A directory's also has the three
// things a directory has — what is in it, what happened in it, and who may
// do what there. All three belong to directories (OKF keeps log.md in one,
// and a rule is set on one), so a concept's bar has no such tabs.

import { esc } from './escape.js';
import { accessHash, crumbTrail, dirHash, idPath, logHash } from './format.js';

const TABS = [
  ['index', '内容', p => p ? dirHash(p) : '#/'],
  ['log', '履歴', logHash],
  ['access', 'アクセス', accessHash],
];

// placeBar draws the bar for a directory, '' being the whole base.
//
// アクセス is offered where the server answered for the rules, whole or the
// ones that name the caller, and always on its own page, which a caller may reach another way.
//
// acts is what can be done in the place, as markup: only the page that
// shows what is in it has any.
export function placeBar(dir, tab, { acts = '' } = {}) {
  const segs = dir ? dir.split('/') : [];
  const trail = segs.length ? crumbTrail(segs.slice(0, -1), segs.at(-1))
    : '<span aria-current="page">ナレッジ全体</span>';
  const links = TABS.map(([name, label, hash]) => {
    const here = tab === name;
    const cls = name === 'access' && !here ? ' class="policy-only"' : '';
    return `<a${cls} href="${hash(dir)}"${here ? ' aria-current="page"' : ''}>${label}</a>`;
  }).join('');
  return bar(trail, acts, `<nav class="place-tabs" aria-label="表示の切り替え">${links}</nav>`);
}

// conceptBar draws it for a concept, under the name its page has.
export const conceptBar = (id, name, acts) => bar(crumbTrail(id.split('/').slice(0, -1), name), acts);

// conceptLogBar draws it for a concept's history, a page under the
// concept's.
export const conceptLogBar = (id, name) =>
  bar(`${crumbTrail(id.split('/').slice(0, -1))}<a href="#/k/${idPath(id)}">${esc(name)}</a><span aria-current="page">履歴</span>`, '');

const bar = (trail, acts, tabs = '') => `<div class="place">
      <nav class="crumbs" aria-label="場所">${trail}</nav>
      ${acts && `<div class="place-acts">${acts}</div>`}
      ${tabs}
    </div>`;

// ofPlace is "<name>の履歴", with the space a Latin name takes.
export const ofPlace = (name, what) => `${name}${/[!-~]$/.test(name) ? ' ' : ''}の${what}`;
export const placeName = dir => dir ? dir.split('/').at(-1) : 'ナレッジ全体';
