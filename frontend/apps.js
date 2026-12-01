/* Apps tab: list, search, launch/stop. */
(function () {
  'use strict';
  var PF = window.PF, $ = PF.$;
  var apps = [];

  function render() {
    var q = $('appSearch').value.trim().toLowerCase();
    var ul = $('appList');
    ul.innerHTML = '';
    var shown = apps.filter(function (a) {
      return !q || (a.bundleId || '').toLowerCase().indexOf(q) >= 0 || (a.name || '').toLowerCase().indexOf(q) >= 0;
    });
    $('appsMsg').textContent = apps.length ? shown.length + ' of ' + apps.length + ' apps' : '';
    shown.forEach(function (a) {
      var li = PF.el('li');
      var n = PF.el('span', 'n', (a.name ? a.name + '  ' : '') + a.bundleId);
      var l = PF.el('button', 'btn sm', 'Launch');
      var s = PF.el('button', 'btn sm', 'Stop');
      l.onclick = function () { PF.guard(PF.api('POST', PF.dev('/launch-app'), { bundleId: a.bundleId }).then(function () { PF.toast('Launched ' + a.bundleId, true); })); };
      s.onclick = function () { PF.guard(PF.api('POST', PF.dev('/stop-app'), { bundleId: a.bundleId }).then(function () { PF.toast('Stopped ' + a.bundleId, true); })); };
      var u = PF.el('button', 'btn sm danger', 'Uninstall');
      u.onclick = function () { confirmUninstall(a); };
      li.appendChild(n); li.appendChild(l); li.appendChild(s); li.appendChild(u);
      ul.appendChild(li);
    });
  }

  function confirmUninstall(a) {
    var m = PF.modal.open('Uninstall app');
    m.body.appendChild(PF.el('p', 'confirm-text', 'Uninstall ' + (a.name ? a.name + ' (' + a.bundleId + ')' : a.bundleId) + ' from this device? This removes the app and its data.'));
    var row = PF.el('div', 'btn-row');
    var ok = PF.btn('Uninstall', 'danger', function () {
      m.close();
      PF.guardDev(PF.api('DELETE', PF.dev('/apps/' + encodeURIComponent(a.bundleId))).then(function () {
        PF.toast('Uninstalled ' + a.bundleId, true); load();
      }));
    });
    row.appendChild(ok); row.appendChild(PF.btn('Cancel', '', m.close));
    m.body.appendChild(row);
  }

  // Mirrors the server rules (internal/appinstall): Android takes .apk, an iOS
  // device takes .ipa, the simulator cannot run an .ipa. A .zip is checked by the server.
  function installBlocker(name, d) {
    var m = /\.(apk|ipa|zip)$/i.exec(name);
    if (!m) return 'Choose an .apk, .ipa or .zip file (zip an .app to install it)';
    var ext = m[1].toLowerCase();
    if (!d || ext === 'zip') return '';
    var ios = PF.isIOS(d), sim = ios && (d.simulator || d.platform === 'simulator');
    if (!ios && ext === 'ipa') return 'An .ipa cannot be installed on Android';
    if (ios && ext === 'apk') return 'An .apk cannot be installed on iOS';
    if (sim && ext === 'ipa') return 'The iOS Simulator cannot run an .ipa (device build). Install a simulator .app, zipped.';
    return '';
  }

  function installApk(file) {
    var msg = $('installMsg'), btn = $('apkBtn');
    if (!PF.needDevice()) return;
    var bad = installBlocker(file.name, PF.selectedDevice());
    if (bad) { PF.toast(bad); return; }
    msg.hidden = false; btn.disabled = true;
    msg.textContent = 'Uploading ' + file.name + ' 0%';
    PF.upload(PF.dev('/install-app'), 'file', file, function (f, phase) {
      msg.textContent = phase === 'sent' ? 'Uploaded, installing ' + file.name + '...' : 'Uploading ' + file.name + ' ' + Math.round(f * 100) + '%';
    }).then(function () {
      msg.textContent = 'Installed ' + file.name; PF.toast('Installed ' + file.name, true); load();
    }).catch(function (e) {
      msg.textContent = 'Install failed';
      if (e.code === 'UNSUPPORTED' || e.status === 501) PF.toast(e.serverMessage || 'Install is not supported on this device', true);
      else PF.toast(e.message);
    }).then(function () { btn.disabled = false; });
  }
  $('apkBtn').addEventListener('click', function () { if (PF.needDevice()) $('apkFile').click(); });
  $('apkFile').addEventListener('change', function () {
    var f = this.files && this.files[0]; this.value = '';
    if (f) installApk(f);
  });


  // ---- App library (server-side store; install on any compatible device) ----
  var lib = [];
  var TG_LABEL = { 'android': 'Android', 'ios-device': 'iOS device', 'ios-simulator': 'iOS simulator' };

  // Target name of a device, same rule as the server (appinstall.TargetOf).
  function targetOf(d) {
    if (!d) return '';
    if (!PF.isIOS(d)) return 'android';
    return (d.simulator || d.platform === 'simulator') ? 'ios-simulator' : 'ios-device';
  }
  function fmtSize(n) {
    if (n >= 1 << 30) return (n / (1 << 30)).toFixed(1) + ' GB';
    if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + ' MB';
    return Math.max(1, Math.round(n / 1024)) + ' KB';
  }

  function renderLib() {
    var ul = $('libList'), d = PF.selectedDevice(), tg = targetOf(d);
    ul.innerHTML = '';
    var m = $('libMsg');
    m.hidden = !!lib.length; m.textContent = lib.length ? '' : 'The library is empty. Add an .apk, .ipa or a .zip (zip an .app).';
    lib.forEach(function (e) {
      var ok = !!tg && e.targets.indexOf(tg) >= 0;
      var li = PF.el('li', ok || !tg ? '' : 'dim');
      li.appendChild(PF.el('span', 'n', e.name));
      li.appendChild(PF.el('span', 'sz', fmtSize(e.size)));
      e.targets.forEach(function (t) { li.appendChild(PF.el('span', 'tg ' + t, TG_LABEL[t] || t)); });
      var b = PF.el('button', 'btn sm', 'Install');
      b.disabled = !ok;
      b.title = !d ? 'Select a device first' : ok ? 'Install on ' + (d.name || d.id) : 'Not compatible with this device';
      b.onclick = function () { installFromLib(e, b); };
      var x = PF.el('button', 'btn sm danger', 'Remove');
      x.onclick = function () { confirmRemoveLib(e); };
      li.appendChild(b); li.appendChild(x);
      ul.appendChild(li);
    });
  }

  function loadLib() {
    PF.api('GET', '/app-library').then(function (r) { lib = r || []; renderLib(); })
      .catch(function (e) { $('libMsg').hidden = false; $('libMsg').textContent = 'Could not load the library.'; PF.toast(e.message); });
  }

  function installFromLib(e, btn) {
    if (!PF.needDevice()) return;
    var msg = $('installMsg'), id = PF.selectedId;
    msg.hidden = false; msg.textContent = 'Installing ' + e.name + '...'; btn.disabled = true;
    PF.api('POST', PF.dev('/install-from-library'), { id: e.id }).then(function () {
      msg.textContent = 'Installed ' + e.name; PF.toast('Installed ' + e.name, true);
      if (id === PF.selectedId) load();
    }).catch(function (er) {
      msg.textContent = 'Install failed';
      if (er.code === 'UNSUPPORTED' || er.status === 501 || er.code === 'INCOMPATIBLE_PACKAGE') PF.toast(er.serverMessage || 'Cannot install this package here', true);
      else PF.toast(er.message);
    }).then(function () { renderLib(); });
  }

  function confirmRemoveLib(e) {
    var m = PF.modal.open('Remove from library');
    m.body.appendChild(PF.el('p', 'confirm-text', 'Remove ' + e.name + ' from the server library? Apps already installed on devices stay.'));
    var row = PF.el('div', 'btn-row');
    row.appendChild(PF.btn('Remove', 'danger', function () {
      m.close();
      PF.guard(PF.api('DELETE', '/app-library/' + e.id).then(function () { PF.toast('Removed ' + e.name, true); loadLib(); }));
    }));
    row.appendChild(PF.btn('Cancel', '', m.close));
    m.body.appendChild(row);
  }

  function addToLib(file) {
    if (!/\.(apk|ipa|zip)$/i.test(file.name)) { PF.toast('Choose an .apk, .ipa or .zip file (zip an .app)'); return; }
    var msg = $('installMsg'), btn = $('libAddBtn');
    msg.hidden = false; btn.disabled = true; msg.textContent = 'Uploading ' + file.name + ' 0%';
    PF.upload('/app-library', 'file', file, function (f, phase) {
      msg.textContent = phase === 'sent' ? 'Uploaded, checking ' + file.name + '...' : 'Uploading ' + file.name + ' ' + Math.round(f * 100) + '%';
    }).then(function () {
      msg.textContent = 'Added ' + file.name + ' to the library'; PF.toast('Added ' + file.name, true); loadLib();
    }).catch(function (e) {
      msg.textContent = 'Add failed'; PF.toast(e.serverMessage || e.message);
    }).then(function () { btn.disabled = false; });
  }
  $('libAddBtn').addEventListener('click', function () { $('libFile').click(); });
  $('libFile').addEventListener('change', function () {
    var f = this.files && this.files[0]; this.value = '';
    if (f) addToLib(f);
  });

  function load() {
    loadLib();
    apps = [];
    $('appList').innerHTML = '';
    var d = PF.selectedDevice();
    $('appsTitle').textContent = d ? 'Apps - ' + (d.name || d.id) : 'Apps';
    if (!PF.selectedId) { $('appsMsg').textContent = 'Select a device in the Automation tab.'; return; }
    if (d && d.state !== 'connected') { $('appsMsg').textContent = 'Device is ' + d.state + '.'; return; }
    $('appsMsg').textContent = 'Loading...';
    var id = PF.selectedId;
    PF.api('GET', PF.dev('/apps')).then(function (r) {
      if (id !== PF.selectedId) return;
      apps = r || [];
      if (!apps.length) $('appsMsg').textContent = 'No apps reported.';
      render();
    }).catch(function (e) { $('appsMsg').textContent = 'Failed to load apps.'; PF.toast(e.message); });
  }

  PF.loadApps = load;
  loadLib(); // Apps is the default tab, so the library must not wait for a tab switch
  $('appSearch').addEventListener('input', render);
  $('appsRefresh').addEventListener('click', load);
  PF.hooks.onSelect.push(function () { if (!$('apps-tab').hidden) load(); });
})();
