(function () {
  'use strict';

  window.TrustWera = window.TrustWera || {};

  function parseSafeNext(search) {
    const params = new URLSearchParams(search);
    const next = params.get('next');
    if (!next) return '';
    if (next.startsWith('/') && !next.startsWith('//') && !next.includes('\\')) {
      return next;
    }
    return '';
  }

  document.addEventListener('DOMContentLoaded', () => {
    const form = document.getElementById('register-form');
    if (!form) return;

    const nameInput = document.getElementById('reg-name');
    const phoneInput = document.getElementById('reg-phone');
    const emailInput = document.getElementById('reg-email');
    const passwordInput = document.getElementById('reg-password');
    const formAlert = document.getElementById('register-form-alert');
    const submitBtn = form.querySelector('button[type="submit"]');

    const safeNext = parseSafeNext(window.location.search);

    const inputs = {
      full_name: nameInput,
      phone: phoneInput,
      email: emailInput,
      password: passwordInput
    };

    function clearErrors() {
      if (formAlert) {
        formAlert.textContent = '';
        formAlert.className = 'form-alert';
        formAlert.hidden = true;
      }
      Object.values(inputs).forEach(input => {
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

    function showFormAlert(msg, type = 'error') {
      if (formAlert) {
        formAlert.textContent = msg;
        formAlert.className = `form-alert form-alert--${type}`;
        formAlert.hidden = false;
      }
    }

    function showFieldError(input, msg) {
      if (!input) return;
      input.setAttribute('aria-invalid', 'true');
      const errEl = document.getElementById(input.id + '-error');
      if (errEl) {
        errEl.textContent = msg;
        errEl.hidden = false;
      }
    }

    // If already signed in, go to account
    if (window.TrustWera.auth) {
      window.TrustWera.auth.getUser().then(user => {
        if (user) {
          window.location.href = safeNext || '../account/';
        }
      });
    }

    form.addEventListener('submit', e => {
      e.preventDefault();
      clearErrors();

      const fullName = nameInput.value.trim();
      const phone = phoneInput.value.trim();
      const email = emailInput.value.trim();
      const password = passwordInput.value;

      let valid = true;
      if (!fullName) {
        showFieldError(nameInput, 'Full name is required.');
        valid = false;
      }
      if (!phone) {
        showFieldError(phoneInput, 'Phone number is required.');
        valid = false;
      }
      if (!email) {
        showFieldError(emailInput, 'Email address is required.');
        valid = false;
      }
      if (!password || password.length < 8) {
        showFieldError(passwordInput, 'Password must be at least 8 characters.');
        valid = false;
      }
      if (!valid) return;

      submitBtn.disabled = true;
      const originalText = submitBtn.textContent;
      submitBtn.textContent = 'Creating account…';

      fetch('/api/register', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json'
        },
        credentials: 'same-origin',
        body: JSON.stringify({
          full_name: fullName,
          phone: phone,
          email: email,
          password: password
        })
      })
        .then(async res => {
          const data = await res.json().catch(() => ({}));
          if (res.ok && res.status === 201) {
            showFormAlert('Account created successfully! Redirecting…', 'success');
            setTimeout(() => {
              window.location.href = safeNext || '../account/';
            }, 500);
            return;
          }

          if (res.status === 400 || res.status === 409) {
            if (data.field && inputs[data.field]) {
              showFieldError(inputs[data.field], data.error || 'Invalid field.');
            } else {
              showFormAlert(data.error || 'Validation error.');
            }
          } else {
            showFormAlert(data.error || 'Failed to create account. Please try again.');
          }
        })
        .catch(() => {
          showFormAlert('Network error. Could not connect to the server.');
        })
        .finally(() => {
          submitBtn.disabled = false;
          submitBtn.textContent = originalText;
        });
    });
  });
})();
