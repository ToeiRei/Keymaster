// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// "keymaster server admin" puts the code of a login link behind the #, which
// browsers send to nobody. This has to run before the router, which rewrites
// the address. The code works once, so it does not stay in the history.

/** The code of the login link this page was opened with. */
export const code = /^#login=([A-Z2-7]+)$/.exec(location.hash)?.[1]
if (code) history.replaceState(null, '', '#/')
