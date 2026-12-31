// What the policy lets this caller do, for the pages that offer it. The
// answer is the server's (GET /api/v1/access, `mine`): a button that can
// only be refused is not drawn, and the server stays the one that
// refuses. Until it has answered, or where it will not, nothing is
// taken away.

import { may } from './policy.js';

let mine; // the rules naming this caller, or undefined where nothing bounds them
export function setMine(rules) { mine = rules; }

export const mayVerify = id => may(mine, 'verify', id);

// mayRemove is about rejecting, deleting and moving, which take what was
// once verified away from where people look for it: that is for whoever
// may verify it, and the rest for whoever may write (decision 0177).
// An edit that voided the verification does not change which it is.
export const mayRemove = (id, everVerified) => may(mine, everVerified ? 'verify' : 'write', id);
