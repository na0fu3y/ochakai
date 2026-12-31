// Boot: the chrome that belongs to no view, then the first render.

import { markPosture } from './api.js';
import { initCopyButtons } from './clipboard.js';
import { initPalette } from './palette.js';
import { refreshQueues } from './queues.js';
import { route } from './router.js';
import './sidebar.js';
import { refreshTree } from './tree.js';
import { markAccessTab } from './views/access.js';

refreshTree();
refreshQueues();
markAccessTab();
initPalette();
initCopyButtons();
// The first view waits for the deployment's answer about itself. A view
// reads what the deployment can do when it draws — whether it names a
// billing project, an OAuth client, an agent — and one drawn before the
// answer arrived asked for a billing project the deployment had already
// named (the seed view on a reload of #/seed, 2026-09-25). markPosture
// never rejects, and later views are drawn long after it resolved.
markPosture().then(route);
