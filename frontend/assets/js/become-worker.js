(function () {
  'use strict';

  window.TrustWera = window.TrustWera || {};

  document.addEventListener('DOMContentLoaded', () => {
    const form = document.getElementById('become-worker-form');
    if (!form) return;

    const nameInput = document.getElementById('bw-name');
    const phoneInput = document.getElementById('bw-phone');
    const emailInput = document.getElementById('bw-email');
    const passwordInput = document.getElementById('bw-password');
    const locationInput = document.getElementById('bw-location');
    const yearsInput = document.getElementById('bw-years');
    const bioInput = document.getElementById('bw-bio');
    const skillsSelect = document.getElementById('bw-skills');
    const formAlert = document.getElementById('bw-form-alert');
    const successCard = document.getElementById('bw-success-card');
    const submitBtn = form.querySelector('button[type="submit"]');

    const inputs = {
      full_name: nameInput,
      phone: phoneInput,
      email: emailInput,
      password: passwordInput,
      location_area: locationInput,
      years_experience: yearsInput,
      bio: bioInput,
      skill_ids: skillsSelect
    };

    // Load skills from /api/skills
    fetch('/api/skills')
      .then(res => res.json())
      .then(skills => {
        if (Array.isArray(skills) && skillsSelect) {
          skillsSelect.innerHTML = '';
          skills.forEach(skill => {
            const opt = document.createElement('option');
            opt.value = skill.id;
            opt.textContent = skill.name.charAt(0).toUpperCase() + skill.name.slice(1) + (skill.category ? ` (${skill.category})` : '');
            skillsSelect.appendChild(opt);
          });
        }
      })
      .catch(() => {
        // Fallback default skills if API unreachable
      });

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

    form.addEventListener('submit', e => {
      e.preventDefault();
      clearErrors();

      const fullName = nameInput.value.trim();
      const phone = phoneInput.value.trim();
      const email = emailInput.value.trim();
      const password = passwordInput.value;
      const locationArea = locationInput.value.trim();
      const bio = bioInput ? bioInput.value.trim() : '';

      let yearsExp = null;
      if (yearsInput && yearsInput.value.trim() !== '') {
        const y = parseInt(yearsInput.value.trim(), 10);
        if (!isNaN(y)) {
          yearsExp = y;
        }
      }

      const selectedSkillIDs = [];
      if (skillsSelect) {
        Array.from(skillsSelect.selectedOptions).forEach(opt => {
          const val = parseInt(opt.value, 10);
          if (!isNaN(val) && val > 0) {
            selectedSkillIDs.push(val);
          }
        });
      }

      let valid = true;
      if (!fullName) {
        showFieldError(nameInput, 'Full name is required.');
        valid = false;
      }
      if (!phone) {
        showFieldError(phoneInput, 'Kenyan phone number is required.');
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
      if (!locationArea) {
        showFieldError(locationInput, 'Location area is required.');
        valid = false;
      }
      if (selectedSkillIDs.length === 0) {
        showFieldError(skillsSelect, 'Please select at least one skill or trade.');
        valid = false;
      }
      if (!valid) return;

      submitBtn.disabled = true;
      const originalText = submitBtn.textContent;
      submitBtn.textContent = 'Registering profile…';

      const payload = {
        full_name: fullName,
        phone: phone,
        email: email,
        password: password,
        location_area: locationArea,
        skill_ids: selectedSkillIDs,
        bio: bio || null,
        years_experience: yearsExp
      };

      fetch('/api/register/worker', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json'
        },
        credentials: 'same-origin',
        body: JSON.stringify(payload)
      })
        .then(async res => {
          const data = await res.json().catch(() => ({}));
          if (res.ok && res.status === 201) {
            form.hidden = true;
            if (successCard) {
              successCard.hidden = false;
            }
            return;
          }

          if (res.status === 400 || res.status === 409) {
            if (data.field && inputs[data.field]) {
              showFieldError(inputs[data.field], data.error || 'Invalid value.');
            } else {
              showFormAlert(data.error || 'Validation error.');
            }
          } else {
            showFormAlert(data.error || 'Failed to register worker profile. Please try again.');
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
