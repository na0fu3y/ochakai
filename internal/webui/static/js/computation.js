// An Attested Computation as a reader uses it: the text that is run, the
// values it is given, and how it is run. The document keeps the three in
// two places — the text under `# Computation` in the body, the rest in the
// frontmatter — so the page used to show the first and leave the second
// to somebody who reads YAML.
//
// The text is the body's own and is never altered here. ochakai runs
// nothing (docs/spec/loop.md): this says how it is run, and with what.

import { esc } from './escape.js';

// How much of a text is shown before the rest is asked for.
export const SHOWN_LINES = 14;

// computationText is the first code block under the body's Computation
// heading, or null where the body has no such thing and is drawn as any
// other. A heading inside a code block is not one.
export function computationText(body) {
  const lines = String(body ?? '').split('\n');
  const fenceOf = l => (/^(`{3,}|~{3,})/.exec(l) || [])[1] || '';
  const closes = (l, fence) => fenceOf(l).startsWith(fence) && !l.trim().replaceAll(fence[0], '');
  let fence = '';
  let under = false;
  let from = -1;
  for (let i = 0; i < lines.length; i++) {
    if (fence) {
      if (!closes(lines[i], fence)) continue;
      if (from >= 0) return lines.slice(from, i).join('\n');
      fence = '';
    } else if (fenceOf(lines[i])) {
      fence = fenceOf(lines[i]);
      if (under) from = i + 1;
    } else if (/^#{1,6}\s+computation\s*$/i.test(lines[i])) under = true;
    else if (lines[i].trim()) under = false;
  }
  return null;
}

// placeComputation puts the panel where the rendered body has that
// heading and its code. The body is rendered whole first, so its
// footnotes and its outline stay one document's.
export function placeComputation(html, panel) {
  return html.replace(/<h([1-6]) id="computation">(?:(?!<\/h\1>)[\s\S])*<\/h\1>\s*<pre>[\s\S]*?<\/pre>/, () => panel);
}

// codeHTML marks the declared parameters where the text takes them, and
// folds what is past the first screenful. The folded lines stay inside the
// block, so copying it copies all of it.
export function codeHTML(code, names = []) {
  const known = new Set(names);
  const draw = s => esc(s).replace(/@([A-Za-z_]\w*)/g, (m, n) => (known.has(n) ? `<mark>${m}</mark>` : m));
  const lines = String(code).split('\n');
  // Two or three lines more are shown rather than put behind a button.
  if (lines.length <= SHOWN_LINES + 3) return { html: draw(code), folded: 0 };
  return {
    html: `${draw(lines.slice(0, SHOWN_LINES).join('\n'))}<span class="code-rest" hidden>\n${draw(lines.slice(SHOWN_LINES).join('\n'))}</span>`,
    folded: lines.length - SHOWN_LINES,
  };
}

// computationHTML is what goes into the panel. `values` is the frontmatter
// once it has been read, and nothing before. ref draws an address the
// frontmatter names: a concept, a file, or a page elsewhere.
export function computationHTML(code, values = {}, ref = esc) {
  const params = (Array.isArray(values.parameters) ? values.parameters : []).filter(p => p && p.name);
  const { html, folded } = codeHTML(code, params.map(p => p.name));
  const { resource: runs, receipt } = values.executor || {};
  const { resource: checks } = values.attester || {};
  const how = [
    runs ? ['実行のしかた', ref(runs)] : null,
    Array.isArray(receipt) && receipt.length ? ['実行の控え', receipt.map(r => `<code>${esc(r)}</code>`).join('、')] : null,
    checks ? ['控えの照合', ref(checks)] : null,
  ].filter(Boolean);
  return `<section class="code-panel" aria-labelledby="computation">
      <h2 id="computation">計算</h2>
      <pre>${html}</pre>
      ${folded ? `<button type="button" class="code-more" aria-expanded="false" data-more="残り ${folded} 行を表示">残り ${folded} 行を表示</button>` : ''}
    </section>
    ${params.length ? `<h3>渡す値</h3>
      <div class="scroll-x"><table><thead><tr><th>名前</th><th>型</th><th>必須</th></tr></thead><tbody>${params.map(p => `
        <tr><td class="mono">${esc(p.name)}</td><td class="mono">${esc(p.type || '')}</td><td>${p.required ? '必須' : '任意'}</td></tr>`).join('')}
      </tbody></table></div>` : ''}
    ${how.length ? `<dl class="how-to-run">${how.map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl>` : ''}`;
}
