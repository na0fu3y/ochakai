// The Skills a person can start with a slash on the agent's page. The
// server resolves the command (internal/agent/command.go); this says
// which ones there are and what to type for each, by the same rules.

const last = id => id.slice(id.lastIndexOf('/') + 1);

// commandsOf sorts a listing's Skills into the ones the agent will follow
// — a person confirmed them — and the ones it will refuse. A name is the
// id's last segment, or the whole id where two Skills share that segment.
export function commandsOf(hits) {
  const live = hits.filter(h => h.status !== 'deprecated');
  const count = new Map();
  for (const h of live) count.set(last(h.id), (count.get(last(h.id)) || 0) + 1);
  const all = live.map(h => ({ ...h, command: count.get(last(h.id)) > 1 ? h.id : last(h.id) }));
  return {
    ready: all.filter(h => h.trust === 'human-reviewed'),
    waiting: all.filter(h => h.trust !== 'human-reviewed'),
  };
}

// typedCommand is what follows the slash while the message is nothing but
// a command being named, or null once it is anything else. The full-width
// slash is what a Japanese input method types.
export function typedCommand(text) {
  const m = /^[/／](\S*)$/.exec(text);
  return m && m[1];
}

// matching narrows by what a person would remember of a procedure: its
// command, its title, or a word of its description. A command that starts
// with the word comes before one that only holds it.
export function matching(skills, word) {
  const w = word.normalize('NFC').toLowerCase();
  const starts = h => h.command.toLowerCase().startsWith(w);
  return skills
    .filter(h => [h.command, h.id, h.title, h.description].some(s => (s || '').toLowerCase().includes(w)))
    .sort((a, b) => starts(b) - starts(a));
}
