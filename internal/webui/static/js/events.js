// Reading an answer that arrives as server-sent events (decision 0171).
// EventSource only sends a GET, and the question travels in a body.

// lastEvent reads body to its end, hands each event before the last to
// onEvent as (name, data), and returns the data of the one named answer.
// An event named error throws what a refused call throws.
export async function lastEvent(body, onEvent) {
  const reader = body.getReader();
  const text = new TextDecoder(); // holds back a character split between chunks
  let rest = '';
  for (;;) {
    const { done, value } = await reader.read().catch(e => {
      throw Object.assign(e, { code: 'unreachable' }); // the connection dropped
    });
    if (done) break;
    const blocks = (rest + text.decode(value, { stream: true })).split('\n\n');
    rest = blocks.pop();
    for (const block of blocks) {
      const name = /^event: (.*)$/m.exec(block)?.[1];
      const data = JSON.parse(/^data: (.*)$/m.exec(block)?.[1] || 'null');
      if (name === 'answer') return data;
      if (name === 'error') throw Object.assign(new Error(data.error), { code: data.code });
      onEvent(name, data);
    }
  }
  throw Object.assign(new Error('the answer was cut off'), { code: 'unreachable' });
}
