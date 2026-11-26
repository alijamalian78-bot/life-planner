/* All page behaviour lives here, so the Content-Security-Policy can forbid inline scripts. */
(function () {
  'use strict';

  // quick date buttons ("امروز" / "فردا") fill the date field of their own form
  document.addEventListener('click', function (e) {
    var b = e.target.closest('[data-set]');
    if (!b) return;
    var f = b.closest('form');
    if (f) f.querySelector('[name=due]').value = b.dataset.set;
  });

  // forms with data-confirm ask before submitting
  document.addEventListener('submit', function (e) {
    var msg = e.target.getAttribute && e.target.getAttribute('data-confirm');
    if (msg && !window.confirm(msg)) e.preventDefault();
  });

  // selects with data-autosubmit submit their form on change
  document.addEventListener('change', function (e) {
    if (e.target.hasAttribute && e.target.hasAttribute('data-autosubmit') && e.target.form) e.target.form.submit();
  });

  // calendar: the "+" of a day fills the date in the task form
  document.querySelectorAll('.add-day').forEach(function (b) {
    b.addEventListener('click', function () {
      var form = document.querySelector('.task-form');
      if (!form) return;
      form.querySelector('[name=due]').value = b.dataset.date;
      form.querySelector('[name=title]').focus();
      window.scrollTo({ top: 0, behavior: 'smooth' });
    });
  });

  var $ = function (sel, root) { return (root || document).querySelector(sel); };
  var $$ = function (sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); };
  var digits = '۰۱۲۳۴۵۶۷۸۹';
  var fa = function (v) { return String(v).replace(/\d/g, function (d) { return digits[d]; }); };

  // ---- mobile navigation
  var toggle = $('[data-nav-toggle]');
  var scrim = $('.scrim');
  var setNav = function (open) {
    document.body.classList.toggle('nav-open', open);
    if (toggle) toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
    if (scrim) scrim.hidden = !open;
  };
  if (toggle) toggle.addEventListener('click', function () { setNav(!document.body.classList.contains('nav-open')); });
  if (scrim) scrim.addEventListener('click', function () { setNav(false); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') setNav(false); });

  // ---- live clock on the dashboard (uses the time zone chosen in settings)
  var clock = document.getElementById('clock');
  if (clock) {
    var tick = function () {
      var opts = { hour: '2-digit', minute: '2-digit', hour12: clock.dataset.fmt === '12' };
      if (clock.dataset.tz) opts.timeZone = clock.dataset.tz;
      try { clock.textContent = new Intl.DateTimeFormat('fa-IR-u-nu-arabext', opts).format(new Date()); }
      catch (err) { clock.textContent = new Date().toLocaleTimeString(); }
    };
    tick();
    setInterval(tick, 15000);
  }

  // ---- task form: progress read-out, repeat fields
  var range = $('[data-range]');
  if (range) {
    var out = $('[data-range-out]');
    range.addEventListener('input', function () { out.textContent = fa(range.value); });
  }
  var showFor = function (select, attr) {
    $$('[' + attr + ']').forEach(function (el) {
      el.hidden = el.getAttribute(attr).split(' ').indexOf(select.value) === -1;
    });
  };
  var repeat = $('[data-repeat]');
  if (repeat) { showFor(repeat, 'data-repeat-show'); repeat.addEventListener('change', function () { showFor(repeat, 'data-repeat-show'); }); }
  var goal = $('[data-goal]');
  if (goal) { showFor(goal, 'data-goal-show'); goal.addEventListener('change', function () { showFor(goal, 'data-goal-show'); }); }

  // ---- finance: only offer categories of the chosen type
  var txType = $('[data-tx-type]');
  var txCat = $('[data-tx-cat]');
  if (txType && txCat) {
    var filterCats = function () {
      $$('option[data-type]', txCat).forEach(function (o) { o.hidden = o.dataset.type !== txType.value; o.disabled = o.hidden; });
      if (txCat.selectedOptions[0] && txCat.selectedOptions[0].disabled) txCat.value = '';
    };
    txType.addEventListener('change', filterCats);
    filterCats();
  }

  // ---- calendar: drag a task onto another day
  var cal = document.getElementById('calendar');
  if (cal) {
    var dragged = null;
    var zones = '.cell[data-date], .wday[data-date], .dayview[data-date]';
    cal.addEventListener('dragstart', function (e) {
      var chip = e.target.closest && e.target.closest('.chip[data-task]');
      if (!chip) return;
      dragged = chip;
      chip.classList.add('dragging');
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', chip.dataset.task);
    });
    cal.addEventListener('dragend', function () {
      if (dragged) dragged.classList.remove('dragging');
      dragged = null;
      $$('.drop', cal).forEach(function (z) { z.classList.remove('drop'); });
    });
    cal.addEventListener('dragover', function (e) {
      var z = dragged && e.target.closest(zones);
      if (!z) return;
      e.preventDefault();
      $$('.drop', cal).forEach(function (x) { if (x !== z) x.classList.remove('drop'); });
      z.classList.add('drop');
    });
    cal.addEventListener('drop', function (e) {
      var z = dragged && e.target.closest(zones);
      if (!z) return;
      e.preventDefault();
      var chip = dragged;
      if (chip.parentElement === z) return;
      var body = new URLSearchParams({ _csrf: cal.dataset.csrf, date: z.dataset.date });
      fetch(cal.dataset.moveUrl.replace('__ID__', chip.dataset.task), {
        method: 'POST', credentials: 'same-origin', body: body,
        headers: { 'Content-Type': 'application/x-www-form-urlencoded', 'Accept': 'application/json' }
      }).then(function (r) { return r.json(); }).then(function (res) {
        if (res.ok) window.location.reload();
        else window.alert(res.error || 'جابه‌جایی انجام نشد.');
      }).catch(function () { window.alert('ارتباط با سرور برقرار نشد.'); });
    });
  }

  // ---- reminders: poll every minute, update the badges and show them as DESKTOP (system) notifications.
  // Nothing is drawn inside the page itself.
  var pollUrl = document.body.dataset.poll;
  if (pollUrl) {
    var browserOn = document.body.dataset.browserNotify === '1';
    var KEY = 'pl_notified';
    var seen = {};
    try { seen = JSON.parse(localStorage.getItem(KEY) || '{}') || {}; } catch (err) { seen = {}; }
    var remember = function (id) {
      seen[id] = Date.now();
      var cut = Date.now() - 7 * 86400000;
      Object.keys(seen).forEach(function (k) { if (seen[k] < cut) delete seen[k]; });
      try { localStorage.setItem(KEY, JSON.stringify(seen)); } catch (err) { /* storage blocked: may repeat after reload */ }
    };

    var setBadges = function (n) {
      $$('[data-unread]').forEach(function (b) { b.textContent = fa(n); b.hidden = !n; });
    };
    var bridge = window.AndroidBridge;                 // present only inside the Android app (WebView)
    var desktopNotify = function (item) {
      if (seen[item.id]) return;                       // already shown (also in another tab / before a page reload)
      if (bridge) {                                    // Android: a real system notification through the app
        if (!browserOn || !bridge.hasPermission()) return;
        remember(item.id);
        try { bridge.notify(String(item.id), item.title, item.body || '', item.url); } catch (err) { /* ignore */ }
        return;
      }
      if (!browserOn || !('Notification' in window) || Notification.permission !== 'granted') return;
      remember(item.id);
      try {
        var n = new Notification(item.title, { body: item.body, dir: 'rtl', lang: 'fa', tag: 'pl-' + item.id });
        n.onclick = function () { window.focus(); window.location.href = item.url; n.close(); };
      } catch (err) { /* ignore */ }
    };
    var poll = function () {
      fetch(pollUrl, { credentials: 'same-origin', headers: { 'Accept': 'application/json' } })
        .then(function (r) { return r.ok ? r.json() : null; })
        .then(function (res) { if (!res) return; setBadges(res.unread); res.items.forEach(desktopNotify); })
        .catch(function () { /* offline: try again next minute */ });
    };
    setTimeout(poll, 1500);
    setInterval(poll, 60000);                          // keeps running in a background tab, so desktop alerts still arrive
    document.addEventListener('visibilitychange', function () { if (!document.hidden) poll(); });
  }

  // ---- notifications page: ask the browser for permission
  var enable = $('[data-enable-browser-notify]');
  if (enable) {
    var state = $('[data-notify-state]');
    var ab = window.AndroidBridge;
    var show = function () {
      if (ab) { state.textContent = ab.hasPermission() ? 'فعال است ✓ (اعلان سیستم اندروید)' : 'هنوز اجازه داده نشده است.'; return; }
      if (!('Notification' in window)) { state.textContent = 'مرورگر شما از اعلان پشتیبانی نمی‌کند.'; enable.disabled = true; return; }
      state.textContent = Notification.permission === 'granted' ? 'فعال است ✓ (در تنظیمات هم «اعلان مرورگر» را تیک بزن)'
        : (Notification.permission === 'denied' ? 'در مرورگر مسدود شده است؛ از تنظیمات سایت در مرورگر اجازه بده.' : 'هنوز اجازه داده نشده است.');
    };
    enable.addEventListener('click', function () {
      if (ab) { ab.requestPermission(); setTimeout(show, 1500); return; }
      if ('Notification' in window) Notification.requestPermission().then(show);
    });
    var test = $('[data-test-browser-notify]');
    if (test) test.addEventListener('click', function () {
      if (ab) { if (!ab.hasPermission()) { state.textContent = 'ابتدا اجازه‌ی اعلان را بدهید.'; return; } ab.notify('test', 'اعلان آزمایشی', 'یادآوری‌ها همین‌طور نمایش داده می‌شوند.', '/notifications'); return; }
      if (!('Notification' in window) || Notification.permission !== 'granted') { state.textContent = 'ابتدا اجازه‌ی اعلان را بدهید.'; return; }
      new Notification('اعلان آزمایشی', { body: 'اگر این پیام را روی دسکتاپ می‌بینید، یادآوری‌ها همین‌طور نمایش داده می‌شوند.', dir: 'rtl', lang: 'fa' });
    });
    show();
  }
})();

/* ---------- show / hide password (eye button) ----------
   Only input.type is changed, so the typed value, focus and caret stay exactly as they were.
   The button is `hidden` in the markup and enabled here, so without JS the field is a normal password field. */
(function () {
  document.querySelectorAll('.pw-wrap').forEach(function (wrap) {
    var input = wrap.querySelector('input');
    var btn = wrap.querySelector('.pw-toggle');
    if (!input || !btn) return;
    btn.hidden = false;

    function setState(show) {
      input.type = show ? 'text' : 'password';
      btn.setAttribute('aria-pressed', show ? 'true' : 'false');
      var label = show ? 'پنهان کردن رمز عبور' : 'نمایش رمز عبور';
      btn.setAttribute('aria-label', label);
      btn.title = label;
      btn.classList.toggle('is-visible', show);
    }

    // keep focus in the input when the button is pressed with the mouse/touch
    btn.addEventListener('mousedown', function (e) { e.preventDefault(); });

    btn.addEventListener('click', function (e) {
      var wasFocused = document.activeElement === input;
      var start = input.selectionStart, end = input.selectionEnd, dir = input.selectionDirection;
      setState(input.type === 'password');
      if (wasFocused || e.detail !== 0) {
        input.focus({ preventScroll: true });
        var restore = function () {
          try { input.setSelectionRange(start, end, dir || 'none'); } catch (err) { /* ignore */ }
        };
        restore();
        requestAnimationFrame(restore);   // Chromium resets the caret after a type change
      }
    });
  });

  function hideAll() {
    document.querySelectorAll('.pw-wrap').forEach(function (wrap) {
      var input = wrap.querySelector('input');
      var btn = wrap.querySelector('.pw-toggle');
      if (input && btn && input.type !== 'password') {
        input.type = 'password';
        btn.setAttribute('aria-pressed', 'false');
        btn.setAttribute('aria-label', 'نمایش رمز عبور');
        btn.title = 'نمایش رمز عبور';
        btn.classList.remove('is-visible');
      }
    });
  }
  // never leave a password visible after submitting or when coming back via the back button
  document.addEventListener('submit', hideAll);
  window.addEventListener('pageshow', function (e) { if (e.persisted) hideAll(); });
})();

/* ---------- accent colour (settings page) ----------
   Saves the colour in a cookie (read by layout.php so there is no flash of the default blue) and applies it live. */
(function () {
  var root = document.querySelector('[data-accent-ui]');
  if (!root) return;
  var input = root.querySelector('[data-accent-input]');
  var eye = root.querySelector('[data-accent-eyedropper]');
  var auto = root.querySelector('[data-accent-auto]');
  var msg = root.querySelector('[data-accent-msg]');
  var path = root.getAttribute('data-base') || '/';
  var style = document.getElementById('accent-live');
  if (!style) { style = document.createElement('style'); style.id = 'accent-live'; document.head.appendChild(style); }

  function onColor(hex) {
    var r = parseInt(hex.substr(1, 2), 16), g = parseInt(hex.substr(3, 2), 16), b = parseInt(hex.substr(5, 2), 16);
    return (0.299 * r + 0.587 * g + 0.114 * b) > 150 ? '#06101f' : '#ffffff';
  }
  function apply(hex) {
    style.textContent = ':root{--accent:' + hex + ';--on-accent:' + onColor(hex) + '}';
    input.value = hex;
    document.cookie = 'pl_accent=' + hex + '; path=' + path + '; max-age=31536000; SameSite=Lax';
    msg.textContent = 'رنگ ذخیره شد: ' + hex.toUpperCase();
  }
  var m = document.cookie.match(/(?:^|; )pl_accent=(#[0-9a-fA-F]{6})/);
  if (m) input.value = m[1];

  input.addEventListener('input', function () { apply(input.value); });
  auto.addEventListener('click', function () {
    style.textContent = '';
    document.cookie = 'pl_accent=; path=' + path + '; max-age=0; SameSite=Lax';
    msg.textContent = 'به رنگ خودکار برگشت (در بارگذاری بعدی صفحه کامل می‌شود).';
    location.reload();
  });
  if ('EyeDropper' in window) {
    eye.hidden = false;
    eye.addEventListener('click', function () {
      new window.EyeDropper().open().then(function (res) {
        if (/^#[0-9a-fA-F]{6}$/.test(res.sRGBHex)) apply(res.sRGBHex);
      }).catch(function () { /* cancelled */ });
    });
  } else {
    msg.textContent = 'قطره‌چکان در این مرورگر نیست؛ از «انتخاب دستی» استفاده کنید.';
  }
})();
