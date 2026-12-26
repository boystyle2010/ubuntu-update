// Run by TestTerminalHistoryKeepsNoPasswords (node). A small screen stands in for
// xterm.js: echo() is what the shell prints back, key() is what the person types.
const store = { uu_term_hist: '["old-sudo-password"]' };
global.localStorage = { getItem: k => (k in store ? store[k] : null), setItem: (k, v) => { store[k] = v; }, removeItem: k => { delete store[k]; } };
global.requestAnimationFrame = f => f();
global.esc = s => s;
global.uiIcon = () => '';
const box = { innerHTML: '', hidden: true, classList: { toggle: (_, h) => { box.hidden = h; } } };
global.document = { getElementById: () => box };
const COLS = 20; // narrow: long commands wrap
let rows = [{ text: '', isWrapped: false }];
const last = () => rows[rows.length - 1];
global.termState = { term: {
  buffer: { active: {
    baseY: 0, get cursorY() { return rows.length - 1; }, get cursorX() { return last().text.length; },
    getLine: i => rows[i] && { isWrapped: rows[i].isWrapped, translateToString: (_, a = 0, b = COLS) => rows[i].text.padEnd(COLS).slice(a, b) },
  } },
  registerMarker: () => ({ line: rows.length - 1, dispose() {} }),
} };
const ts = require(process.argv[2]);
function echo(s) {
  for (const c of s) {
    if (c === '\n') rows.push({ text: '', isWrapped: false });
    else { if (last().text.length === COLS) rows.push({ text: '', isWrapped: true }); last().text += c; }
  }
  if (ts.tsScreen) ts.tsScreen(); // xterm.js reports new output
}
function key(s, shown) { for (const c of s) { ts.tsTrack(c); if (shown) echo(shown === true ? c : shown); } }
const fail = [];
const is = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) fail.push(`${what}: ${JSON.stringify(got)}, want ${JSON.stringify(want)}`); };
const wait = ms => new Promise(r => setTimeout(r, ms));
(async () => {
  is('old list removed', 'uu_term_hist' in store, false);
  echo('me@host:~$ '); key('sudo apt update', true); ts.tsTrack('\r'); echo('\n[sudo] password for me: ');
  key('df', false); is('no suggestions for a password', box.hidden, true);
  ts.tsTrack('\r'); echo('\nSorry, try again.\n[sudo: password] ');
  key('dfpw12', '*'); ts.tsTrack('\r'); echo('\nHit:1 http://archive\nme@host:~$ '); // sudo with pwfeedback
  // Slow link: Enter leaves before the last letters are printed.
  key('uptime', false); ts.tsTrack('\r'); await wait(100); echo('uptime\n 10:00 up\nme@host:~$ ');
  key('echo x | sudo -S id', true); ts.tsTrack('\r'); echo('\n');
  await wait(900);
  is('history', ts.tsHistory(), ['uptime', 'sudo apt update']);
  echo('me@host:~$ '); key('df', true);
  is('suggestions for a command', box.hidden, false);
  if (fail.length) { console.error(fail.join('\n')); process.exit(1); }
})();
