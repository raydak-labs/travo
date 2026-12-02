// Public UI seam checks against the mock daemon. HTTP stubs use generated API
// shapes for guarded states; no device payloads or real router are fabricated.
import assert from 'node:assert/strict';
import { mkdirSync } from 'node:fs';
import { launchChrome } from './cdp.mjs';

const base = `http://localhost:${process.env.WEB_PORT ?? 18192}`;
const out = 'web/screenshots/after';
mkdirSync(out, { recursive: true });
const chrome = await launchChrome();
const pause = (ms = 100) => new Promise((r) => setTimeout(r, ms));
async function wait(expression) {
  for (let i = 0; i < 100; i++) {
    if (await chrome.evaluate(expression)) return;
    await pause();
  }
  throw new Error(`UI did not reach: ${expression}`);
}
async function check(expression, message) {
  assert.ok(await chrome.evaluate(expression), message);
}
async function key(key, code = key, modifiers = 0) {
  const windowsVirtualKeyCode = { Tab: 9, Enter: 13, Escape: 27, ' ': 32, ArrowDown: 40 }[key];
  await chrome.send('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key,
    code,
    modifiers,
    windowsVirtualKeyCode,
    text: key === 'Enter' ? '\r' : key === ' ' ? ' ' : undefined,
  });
  await chrome.send('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key,
    code,
    modifiers,
    windowsVirtualKeyCode,
  });
  await pause();
}
async function click(selector) {
  await wait(`!!document.querySelector(${JSON.stringify(selector)})`);
  const point = await chrome.evaluate(
    `(() => {const el=document.querySelector(${JSON.stringify(selector)});el.scrollIntoView({block:'center'});const r=el.getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2};})()`,
  );
  await chrome.send('Input.dispatchMouseEvent', {
    type: 'mousePressed',
    button: 'left',
    clickCount: 1,
    ...point,
  });
  await chrome.send('Input.dispatchMouseEvent', {
    type: 'mouseReleased',
    button: 'left',
    clickCount: 1,
    ...point,
  });
  await pause();
}
async function focusText(text) {
  await chrome.evaluate(
    `Array.from((document.querySelector('[role="dialog"]:not([data-state="closed"]),[role="alertdialog"]:not([data-state="closed"])') ?? document).querySelectorAll('button,a')).find(e=>e.textContent.trim()===${JSON.stringify(text)}).focus()`,
  );
}
async function activate(text, activation = 'Enter') {
  await focusText(text);
  await key(activation);
}
async function fill(selector, value) {
  await chrome.evaluate(
    `(() => { const el=document.querySelector(${JSON.stringify(selector)});el.focus();el.select(); })()`,
  );
  await chrome.send('Input.insertText', { text: value });
}
async function noOverflow() {
  await check(
    `document.documentElement.scrollWidth <= innerWidth && [...document.querySelectorAll('main,[role="dialog"]')].every(e => e.scrollWidth <= e.clientWidth + 1)`,
    'no horizontal overflow',
  );
}
// On-demand responses model API states, not router captures. Record paths/methods
// only: submitted passwords, profiles and keys must never enter the test output.
function installHttpSeams() {
  const real = window.fetch;
  window.calls = [];
  window.txnState = 'pending';
  window.updateState = 'idle';
  window.fetch = async (input, init) => {
    const request = new Request(input, init);
    const path = new URL(request.url).pathname;
    const method = request.method;
    const call = { path, method };
    window.calls.push(call);
    const transaction = () => ({
      id: '1234567890abcdef',
      configs: ['wireless'],
      started: '2026-11-13T22:47:16Z',
      summary: 'UI test',
      state: window.txnState,
      window_seconds: 60,
    });
    // Disconnect: refused for lockout until acknowledged, then pending (or the state the
    // check sets in window.disconnectState). Only the acknowledge flag is recorded.
    if (path === '/api/v1/wifi/uplink/disconnect') {
      const ack =
        (
          await request
            .clone()
            .json()
            .catch(() => ({}))
        ).acknowledge_lockout === true;
      call.ack = ack;
      if (window.disconnectNoUplink)
        return Response.json(
          { error: 'No uplink is configured', code: 'wifi_no_uplink' },
          { status: 409 },
        );
      if (!ack && window.disconnectRefuse)
        return Response.json(
          { error: 'Change would disconnect the caller', code: 'wifi_lockout_risk' },
          { status: 409 },
        );
      window.txnState = window.disconnectState ?? 'pending';
      return Response.json(transaction(), { status: 202 });
    }
    if (path === '/api/v1/wifi/join' || path === '/api/v1/vpn/tunnel') {
      window.txnState = 'pending';
      return Response.json(transaction());
    }
    // A confirm whose response is lost: the daemon removed the transaction, so reads 404.
    if (window.confirmLost && path.endsWith('/confirm')) {
      window.transactionGone = true;
      throw new TypeError('Failed to fetch');
    }
    if (window.transactionGone && path.startsWith('/api/v1/transactions/'))
      return Response.json({ code: 'transaction_not_found' }, { status: 404 });
    if (path.startsWith('/api/v1/transactions/')) {
      if (path.endsWith('/confirm')) window.txnState = 'confirmed';
      if (path.endsWith('/rollback')) window.txnState = 'rolled_back';
      return Response.json(transaction());
    }
    if (path === '/api/v1/vpn/profiles' && method === 'GET')
      return Response.json({
        profiles: [{ id: 'test', name: 'Test profile' }],
        selected_id: 'test',
      });
    if (path === '/api/v1/system/update/check')
      return Response.json({
        status: 'available',
        running_version: '0.1.0',
        latest_version: '0.1.1',
        checked_at: null,
      });
    if (path === '/api/v1/system/update/stage')
      return Response.json({ status: 'verified', version: '0.1.1' });
    if (path === '/api/v1/system/update/apply') {
      if (method === 'POST') window.updateState = 'succeeded';
      return Response.json({ state: window.updateState, version: '0.1.1' });
    }
    if (path === '/api/v1/system/reboot')
      return Response.json({ error: 'Pending', code: 'transaction_pending' }, { status: 409 });
    return real(input, init);
  };
}
const writeCount = (path) =>
  `window.calls.filter(c=>c.path===${JSON.stringify(path)} && c.method==='POST').length`;
async function reopenJoinNeighbor2() {
  await key('Enter');
  await wait(`!!document.querySelector('[role="dialog"] [aria-label="Join Neighbor2"]')`);
  await click('[aria-label="Join Neighbor2"]');
  await wait(`!!document.querySelector('[role="dialog"] input')`);
}
async function wifi(width, scheme) {
  await chrome.open(`${base}/#/`, { width, height: 844, scheme });
  await click('a[href="#/internet?connect"]:not(nav a)');
  await wait(
    `location.hash==='#/internet' && !!document.querySelector('[role="dialog"] [aria-label="Join Neighbor2"]')`,
  );
  await key('Escape');
  await wait(`!document.querySelector('[role="dialog"]')`);
  await activate('Connect to WiFi', ' ');
  await wait(
    `!!Array.from(document.querySelectorAll('[role="dialog"] button')).find(e=>e.textContent.trim()==='Scan' && !e.disabled)`,
  );
  await activate('Scan', ' ');
  await wait(
    `!!document.querySelector('[role="dialog"] [aria-label="Join Neighbor2"]') && !!Array.from(document.querySelectorAll('[role="dialog"] button')).find(e=>e.textContent.trim()==='Scan' && !e.disabled)`,
  );
  await click('[aria-label="Join Neighbor2"]');
  await wait(`!!document.querySelector('[role="dialog"] input')`);
  await check(
    `document.activeElement === document.querySelector('[role="dialog"] input')`,
    'join autofocus',
  );
  await check(`${writeCount('/api/v1/wifi/join')} === 0`, 'opening join does not write');
  await check(
    `document.querySelector('[role="dialog"] input').minLength===8 && document.querySelector('[role="dialog"] input').maxLength===63`,
    'password constraints',
  );
  await key('Tab');
  await check(`document.activeElement.textContent.trim()==='Cancel'`, 'join Tab order');
  await key('Tab');
  // Cancel, Save, Join, then back to the password field.
  await key('Tab');
  await key('Tab');
  await check(
    `document.activeElement === document.querySelector('[role="dialog"] input')`,
    'join focus trap',
  );
  await check(
    `getComputedStyle(document.activeElement).outlineStyle !== 'none'`,
    'visible keyboard focus',
  );
  await fill('[role="dialog"] input', 'short');
  await activate('Join');
  await check(`${writeCount('/api/v1/wifi/join')} === 0`, 'invalid key does not submit');
  await chrome.screenshot(`${out}/join-invalid-${width}-${scheme}.png`);
  await key('Escape');
  await wait(`!document.querySelector('[role="dialog"]')`);
  await check(
    `document.activeElement.textContent.trim()==='Connect to WiFi'`,
    'Escape restores Connect to WiFi trigger',
  );
  await reopenJoinNeighbor2();
  await check(
    `document.querySelector('[role="dialog"] input').value === ''`,
    'Escape cleared secret',
  );
  await fill('[role="dialog"] input', 'test-password');
  await activate('Cancel', ' ');
  await wait(`!document.querySelector('[role="dialog"]')`);
  await check(
    `document.activeElement.textContent.trim()==='Connect to WiFi'`,
    'Cancel restores Connect to WiFi trigger',
  );
  await reopenJoinNeighbor2();
  await check(
    `document.querySelector('[role="dialog"] input').value === ''`,
    'Cancel cleared secret',
  );
  await fill('[role="dialog"] input', 'test-password');
  await key('Enter');
  await wait(
    `${writeCount('/api/v1/wifi/join')} === 1 && !document.querySelector('[role="dialog"]')`,
  );
  await wait(`document.body.textContent.includes('Keep this change?')`);
  await activate('Keep change');
  await wait(`document.body.textContent.includes('Change confirmed')`);
  await noOverflow();
  await chrome.evaluate('history.back()');
  await wait(
    `location.hash==='#/' && !!document.querySelector('a[href="#/internet?connect"]:not(nav a)')`,
  );
  if (width === 390) {
    await click('[aria-controls="sidebar"]');
    await wait(`!!document.querySelector('[data-slot="sheet-content"]')`);
    await check(
      `document.getElementById(document.querySelector('[aria-controls="sidebar"]').getAttribute('aria-controls'))?.getAttribute('role') === 'dialog'`,
      'Menu controls the open drawer',
    );
    await check(`document.activeElement.hasAttribute('data-dialog-close')`, 'drawer focuses Close');
    await key('Tab');
    await check(
      `document.activeElement.getAttribute('href')==='#/'`,
      'drawer focus wraps to first nav link',
    );
    await key('Tab', 'Tab', 8);
    await check(
      `document.activeElement.hasAttribute('data-dialog-close')`,
      'drawer reverse Tab traps focus',
    );
    await chrome.screenshot(`${out}/drawer-focus-${width}-${scheme}.png`);
    await key('Escape');
    await wait(`!document.querySelector('[role="dialog"]')`);
    await check(
      `document.activeElement.getAttribute('aria-controls')==='sidebar'`,
      'drawer restores Menu',
    );
    const drawerLink = (href) => `[data-slot="sheet-content"] a[href="${href}"]`;
    for (const href of ['#/', '#/internet']) {
      await click('[aria-controls="sidebar"]');
      await wait(`!!document.querySelector('${drawerLink(href)}')`);
      await click(drawerLink(href));
      await wait(`location.hash === '${href}' && !document.querySelector('[role="dialog"]')`);
    }
    await chrome.evaluate(
      `(() => { const a = document.createElement('a'); a.href = '#/internet?connect'; document.body.append(a); a.click(); a.remove(); })()`,
    );
    await wait(`location.hash === '#/internet' && !!document.querySelector('[role="dialog"]')`);
    await key('Escape');
    await wait(`!document.querySelector('[role="dialog"]')`);
    await chrome.evaluate(`location.hash = '#/'`);
    await wait(`location.hash === '#/'`);
  }
  console.log(`keyboard/Join/Back/drawer ${width} ${scheme}: pass`);
}
async function openRestartConfirm() {
  await wait(`!!document.querySelector('header button[aria-label="Open menu"]')`);
  await chrome.evaluate(`document.querySelector('header button[aria-label="Open menu"]').focus()`);
  await key('Enter');
  await wait(`!!document.querySelector('[data-slot="dropdown-menu-content"]')`);
  const onRestart = `!!document.activeElement?.matches('[data-slot="dropdown-menu-item"]') && document.activeElement.textContent.includes('Restart router')`;
  for (let i = 0; i < 10 && !(await chrome.evaluate(onRestart)); i++) await key('ArrowDown');
  await check(onRestart, 'Restart router is reachable from the keyboard');
  await key('Enter');
  await wait(`!!document.querySelector('[role="alertdialog"]')`);
}
const disconnectPath = '/api/v1/wifi/uplink/disconnect';
const summaryReads = `window.calls.filter(c=>c.path==='/api/v1/wifi' && c.method==='GET').length`;
async function openDisconnectConfirm() {
  await activate('Disconnect');
  await wait(`document.body.textContent.includes('Disconnect the WiFi uplink?')`);
}
async function disconnect(width, scheme) {
  await chrome.open(`${base}/#/internet`, { width, height: 844, scheme });
  await wait(
    `!!Array.from(document.querySelectorAll('main button')).find(e=>e.textContent.trim()==='Disconnect' && !e.disabled)`,
  );
  await chrome.evaluate('window.disconnectRefuse = true; window.disconnectState = undefined');
  await openDisconnectConfirm();
  await check(`${writeCount(disconnectPath)} === 0`, 'disconnect confirmation does not write');
  await chrome.screenshot(`${out}/disconnect-confirm-${width}-${scheme}.png`);
  await activate('Cancel');
  await wait(`!document.querySelector('[role="alertdialog"]')`);
  await check(`${writeCount(disconnectPath)} === 0`, 'cancelled disconnect does not write');
  await openDisconnectConfirm();
  await activate('Disconnect');
  await wait(`document.body.textContent.includes('You may lose access to the router')`);
  await check(
    `${writeCount(disconnectPath)} === 1 && !window.calls.findLast(c=>c.path===${JSON.stringify(disconnectPath)}).ack`,
    'disconnect first sends without acknowledge',
  );
  await activate('Apply anyway');
  await wait(`document.body.textContent.includes('Keep this change?')`);
  await check(
    `${writeCount(disconnectPath)} === 2 && window.calls.findLast(c=>c.path===${JSON.stringify(disconnectPath)}).ack`,
    'lockout override resends acknowledged',
  );
  await activate('Keep change');
  await wait(`document.body.textContent.includes('Change confirmed')`);
  // A disconnect the daemon already rolled back still rereads the uplink status.
  await chrome.evaluate(
    `window.disconnectRefuse = false; window.disconnectState = 'rolled_back'; window.readsBefore = ${summaryReads}`,
  );
  await openDisconnectConfirm();
  await activate('Disconnect');
  await wait(
    `${writeCount(disconnectPath)} === 3 && document.body.textContent.includes('Rolled back')`,
  );
  await wait(`${summaryReads} > window.readsBefore`);
  // A lost confirm response ends in a 404 read, which still rereads the uplink status.
  await chrome.evaluate(
    `window.disconnectState = undefined; window.confirmLost = true; window.readsBefore = ${summaryReads}`,
  );
  await openDisconnectConfirm();
  await activate('Disconnect');
  await wait(`document.body.textContent.includes('Keep this change?')`);
  await activate('Keep change');
  await wait(`${summaryReads} > window.readsBefore`);
  await chrome.evaluate('window.confirmLost = false; window.transactionGone = false');
  // A refusal because the uplink is already gone rereads the status that still showed it.
  await chrome.evaluate(`window.disconnectNoUplink = true; window.readsBefore = ${summaryReads}`);
  await openDisconnectConfirm();
  await activate('Disconnect');
  await wait(`document.body.textContent.includes('Join an uplink first.')`);
  await wait(`${summaryReads} > window.readsBefore`);
  await chrome.evaluate('window.disconnectNoUplink = false');
  await noOverflow();
  console.log(`disconnect ${width} ${scheme}: pass`);
}
async function systemAndVpn(width, scheme) {
  await chrome.open(`${base}/#/system`, { width, height: 844, scheme });
  await openRestartConfirm();
  await check(`${writeCount('/api/v1/system/reboot')} === 0`, 'reboot confirmation does not write');
  await chrome.screenshot(`${out}/reboot-confirm-${width}-${scheme}.png`);
  await activate('Cancel');
  await wait(`!document.querySelector('[role="alertdialog"]')`);
  await check(`${writeCount('/api/v1/system/reboot')} === 0`, 'reboot Cancel does not write');
  await openRestartConfirm();
  await activate('Restart router');
  await wait(`!document.querySelector('[role="alertdialog"]')`);
  await wait(
    `document.body.textContent.includes('Confirm or roll back the pending change first.')`,
  );
  await check(
    `${writeCount('/api/v1/system/reboot')} === 1`,
    'reboot submits only after confirmation',
  );
  await chrome.open(`${base}/#/system/firmware`, { width, height: 844, scheme });
  await wait(
    `!!Array.from(document.querySelectorAll('button')).find(e=>e.textContent.trim()==='Apply update')`,
  );
  await activate('Apply update', ' ');
  await wait(`!!document.querySelector('[role="alertdialog"]')`);
  await check(
    `${writeCount('/api/v1/system/update/apply')} === 0`,
    'update confirmation does not write',
  );
  await chrome.screenshot(`${out}/update-confirm-${width}-${scheme}.png`);
  await activate('Cancel');
  await wait(`!document.querySelector('[role="alertdialog"]')`);
  await check(`${writeCount('/api/v1/system/update/apply')} === 0`, 'update Cancel does not write');
  await activate('Apply update');
  await wait(`!!document.querySelector('[role="alertdialog"]')`);
  await activate('Apply update');
  await wait(`!document.querySelector('[role="alertdialog"]')`);
  await wait(`document.body.textContent.includes('Version 0.1.1 installed.')`);
  await check(`${writeCount('/api/v1/system/update/apply')} === 1`, 'update submits exactly once');
  await noOverflow();
  await chrome.open(`${base}/#/vpn/wireguard`, { width, height: 844, scheme });
  await wait(`document.body.textContent.includes('Test profile')`);
  await activate('Add profile', ' ');
  await wait(`!!document.querySelector('[role="dialog"] textarea')`);
  await check(
    `document.querySelector('[role="dialog"] button[type="submit"]').disabled`,
    'empty VPN import disabled',
  );
  await check(
    `(([t]) => t.required && t.spellcheck === false)([document.querySelector('[role="dialog"] textarea')])`,
    'VPN textarea contract',
  );
  await key('Escape');
  await wait(`!document.querySelector('[role="dialog"]')`);
  const toggleTunnel = async () => {
    await wait(`!!document.querySelector('#wireguard-tunnel-switch:not([disabled])')`);
    await chrome.evaluate(`document.querySelector('#wireguard-tunnel-switch').focus()`);
    await key(' ');
  };
  await toggleTunnel();
  await wait(`document.body.textContent.includes('Keep this change?')`);
  await chrome.screenshot(`${out}/vpn-pending-${width}-${scheme}.png`);
  await activate('Roll back', ' ');
  await wait(`document.body.textContent.includes('Tunnel change rolled back.')`);
  await toggleTunnel();
  await wait(`document.body.textContent.includes('Keep this change?')`);
  await activate('Keep change');
  await wait(`document.body.textContent.includes('Tunnel change confirmed.')`);
  await noOverflow();
  console.log(`reboot/update/VPN controls ${width} ${scheme}: pass`);
}

async function infoTip(width, scheme) {
  await chrome.open(`${base}/#/services/adguard`, { width, height: 844, scheme });
  const trigger = `button[aria-label^="More about"]`;
  const content = `[data-slot="popover-content"]`;
  await wait(`!!document.querySelector(${JSON.stringify(trigger)})`);
  await chrome.evaluate(`document.querySelector(${JSON.stringify(trigger)}).focus()`);
  await key('Enter');
  await wait(`!!document.querySelector(${JSON.stringify(content)})`);
  await check(
    `(c => c.getAttribute('role')==='dialog' && !!c.getAttribute('aria-label') && c.textContent.trim().length > 0)(document.querySelector(${JSON.stringify(content)}))`,
    'InfoTip opens a named dialog from the keyboard',
  );
  await key('Escape');
  await wait(`!document.querySelector(${JSON.stringify(content)})`);
  await check(
    `document.activeElement === document.querySelector(${JSON.stringify(trigger)})`,
    'Escape returns focus to the InfoTip trigger',
  );
  await click(trigger);
  await wait(`!!document.querySelector(${JSON.stringify(content)})`);
  await noOverflow();
  await click(trigger);
  await wait(`!document.querySelector(${JSON.stringify(content)})`);
  console.log(`InfoTip ${width} ${scheme}: pass`);
}

try {
  await chrome.open(`${base}/#/login`, { width: 1280, height: 800 });
  await fill('input', 'mock-password');
  await activate('Sign in');
  await wait(`location.hash==='#/' && !!document.querySelector('dl')`);
  await chrome.send('Page.addScriptToEvaluateOnNewDocument', {
    source: `(${installHttpSeams.toString()})()`,
  });
  for (const width of [390, 1280])
    for (const scheme of ['light', 'dark']) {
      await wifi(width, scheme);
      await systemAndVpn(width, scheme);
      await disconnect(width, scheme);
      await infoTip(width, scheme);
    }
} finally {
  chrome.close();
}
