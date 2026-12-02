(function () {
  'use strict';

  window.TrustWera = window.TrustWera || {};

  function parseSafeNext(search) {
    const params = new URLSearchParams(search);
    const next = params.get('next');
    if (!next) return '';
    // Must start with single slash, not //, no scheme, no control chars
    if (next.startsWith('/') && !next.startsWith('//') && !next.includes('\\')) {
      return next;
    }
    return '';
  }

  document.addEventListener('DOMContentLoaded', () => {
    const form = document.getElementById('login-form');
    if (!form) return;

    const emailInput = document.getElementById('login-email');
    const passwordInput = document.getElementById('login-password');
    const formError = document.getElementById('login-form-error');
    const submitBtn = form.querySelector('button[type="submit"]');

    const safeNext = parseSafeNext(window.location.search);

    function clearErrors() {
      if (formError) {
        formError.textContent = '';
        formError.hidden = true;
      }
      [emailInput, passwordInput].forEach(input => {
        if (input) {
          input.removeAttribute('aria-invalid');
          const errEl = document.getElementById(input.id + '-error');
          if (errEl) {
            errEl.textContent = '';
            errEl.hidden = true;
          }
        }
      });
    }

    function showFormError(msg) {
      if (formError) {
        formError.textContent = msg;
        formError.hidden = false;
      }
    }

    function showFieldError(input, msg) {
      input.setAttribute('aria-invalid', 'true');
      const errEl = document.getElementById(input.id + '-error');
      if (errEl) {
        errEl.textContent = msg;
        errEl.hidden = false;
      }
    }

    // Check if user is already signed in
    if (window.TrustWera.auth) {
      window.TrustWera.auth.getUser().then(user => {
        if (user) {
          const dest = safeNext || '../';
          window.location.href = dest;
        }
      });
    }

    form.addEventListener('submit', e => {
      e.preventDefault();
      clearErrors();

      const email = emailInput.value.trim();
      const password = passwordInput.value;

      let valid = true;
      if (!email) {
        showFieldError(emailInput, 'Email address is required.');
        valid = false;
      }
      if (!password) {
        showFieldError(passwordInput, 'Password is required.');
        valid = false;
      }
      if (!valid) return;

      submitBtn.disabled = true;
      const originalText = submitBtn.textContent;
      submitBtn.textContent = 'Signing in…';

      fetch('/api/auth/login', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json'
        },
        credentials: 'same-origin',
        body: JSON.stringify({ email, password })
      })
        .then(async res => {
          const data = await res.json().catch(() => ({}));
          if (res.ok) {
            const dest = safeNext || '../';
            window.location.href = dest;
            return;
          }

          if (res.status === 401) {
            showFormError('Invalid email or password.');
          } else if (res.status === 429) {
            const retryAfter = res.headers.get('Retry-After') || '60';
            showFormError(`Too many login attempts. Please try again in ${retryAfter} seconds.`);
          } else if (res.status === 400 && data.field) {
            if (data.field === 'email') {
              showFieldError(emailInput, data.error || 'Invalid email');
            } else if (data.field === 'password') {
              showFieldError(passwordInput, data.error || 'Invalid password');
            } else {
              showFormError(data.error || 'Invalid request.');
            }
          } else {
            showFormError(data.error || 'Unable to sign in. Please check your network connection.');
          }
        })
        .catch(() => {
          showFormError('Network error. Could not connect to the server.');
        })
        .finally(() => {
          submitBtn.disabled = false;
          submitBtn.textContent = originalText;
        });
    });
  });
})();
