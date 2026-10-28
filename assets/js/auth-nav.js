(function () {
  'use strict';

  window.TrustWera = window.TrustWera || {};

  let currentUser = null;
  let authChecked = false;
  let authPromise = null;

  function escapeHTML(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#039;');
  }

  function getPathPrefix() {
    // If basePrefix is explicitly defined, use it
    if (typeof window.TrustWera.basePrefix === 'string') {
      return window.TrustWera.basePrefix;
    }
    // Inspect logo href or document location to determine relative folder depth
    const logo = document.querySelector('.navbar__logo');
    if (logo) {
      const href = logo.getAttribute('href') || '';
      if (href.startsWith('../')) {
        return '../';
      }
    }
    const path = window.location.pathname;
    const parts = path.split('/').filter(Boolean);
    // If GitHub Pages /trustwera/<folder>/ or local /<folder>/
    const isSubfolder = parts.length > 0 && !path.endsWith('/index.html') && !path.endsWith('/');
    const lastPart = parts[parts.length - 1];
    if (lastPart && ['workers', 'become-a-worker', 'register', 'login', 'about', 'account', 'home'].includes(lastPart)) {
      return '../';
    }
    return '';
  }

  function getUser() {
    if (authChecked) {
      return Promise.resolve(currentUser);
    }
    if (authPromise) {
      return authPromise;
    }

    if (window.TrustWera.config && window.TrustWera.config.STATIC_PREVIEW) {
      authChecked = true;
      currentUser = null;
      return Promise.resolve(null);
    }

    authPromise = fetch('/api/auth/me', {
      method: 'GET',
      headers: { credentials: 'same-origin' }
    })
      .then(res => {
        if (!res.ok) {
          return null;
        }
        return res.json();
      })
      .then(user => {
        currentUser = user;
        authChecked = true;
        authPromise = null;
        return currentUser;
      })
      .catch(() => {
        currentUser = null;
        authChecked = true;
        authPromise = null;
        return null;
      });

    return authPromise;
  }

  function logout() {
    return fetch('/api/auth/logout', {
      method: 'POST',
      headers: { credentials: 'same-origin' }
    }).finally(() => {
      currentUser = null;
      authChecked = true;
      const prefix = getPathPrefix();
      window.location.href = prefix ? prefix : './';
    });
  }

  function renderNav(user) {
    const containers = document.querySelectorAll('[data-auth-actions]');
    if (containers.length === 0) return;

    const prefix = getPathPrefix();

    containers.forEach(container => {
      if (user) {
        const fullName = user.full_name || 'User';
        const firstName = fullName.trim().split(/\s+/)[0];
        container.innerHTML = `
          <span class="navbar__user-greeting" style="align-self: center; font-size: 0.9rem; font-weight: 500; color: var(--color-text, #1e293b); margin-right: 0.5rem;">
            Hi, <strong>${escapeHTML(firstName)}</strong>
          </span>
          <a href="${prefix}account/" class="btn btn--outline btn--small">Account</a>
          <button type="button" class="btn btn--ghost btn--small btn--logout" id="auth-logout-btn">Log out</button>
        `;

        const logoutBtn = container.querySelector('#auth-logout-btn');
        if (logoutBtn) {
          logoutBtn.addEventListener('click', e => {
            e.preventDefault();
            logout();
          });
        }
      } else {
        container.innerHTML = `
          <a href="${prefix}login/" class="btn btn--ghost">Login</a>
          <a href="${prefix}register/" class="btn btn--outline">Register</a>
          <a href="${prefix}workers/" class="btn btn--primary">Hire a Worker</a>
        `;
      }
    });
  }

  window.TrustWera.auth = {
    getUser,
    logout,
    renderNav,
    getPathPrefix
  };

  document.addEventListener('DOMContentLoaded', () => {
    getUser().then(user => {
      renderNav(user);
    });
  });
})();
