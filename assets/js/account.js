(function () {
  'use strict';

  window.TrustWera = window.TrustWera || {};

  function escapeHTML(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#039;');
  }

  document.addEventListener('DOMContentLoaded', () => {
    const loadingState = document.getElementById('account-loading');
    const clientView = document.getElementById('account-client-view');
    const workerView = document.getElementById('account-worker-view');

    // Make sure auth is checked
    if (!window.TrustWera.auth) {
      window.location.href = '../login/?next=/account/';
      return;
    }

    window.TrustWera.auth.getUser().then(user => {
      if (!user) {
        window.location.href = '../login/?next=/account/';
        return;
      }

      if (loadingState) loadingState.hidden = true;

      if (user.role === 'worker') {
        initWorkerView(user);
      } else {
        initClientView(user);
      }
    });

    function initClientView(user) {
      if (!clientView) return;
      clientView.hidden = false;

      const nameEl = document.getElementById('client-name');
      const emailEl = document.getElementById('client-email');
      if (nameEl) nameEl.textContent = user.full_name || 'Client';
      if (emailEl) emailEl.textContent = user.email || '';
    }

    function initWorkerView(user) {
      if (!workerView) return;
      workerView.hidden = false;

      const workerID = user.worker_id;
      const nameEl = document.getElementById('worker-name');
      const emailEl = document.getElementById('worker-email');
      if (nameEl) nameEl.textContent = user.full_name || 'Worker';
      if (emailEl) emailEl.textContent = user.email || '';

      const availSwitch = document.getElementById('availability-switch');
      const availStatus = document.getElementById('availability-status');
      const kycCard = document.getElementById('kyc-card');
      const editForm = document.getElementById('worker-edit-form');
      const editMsg = document.getElementById('edit-form-msg');
      const skillsSelect = document.getElementById('edit-skills');

      // Populate skills
      fetch('/api/skills')
        .then(res => res.json())
        .then(skills => {
          if (Array.isArray(skills) && skillsSelect) {
            skillsSelect.innerHTML = '';
            skills.forEach(skill => {
              const opt = document.createElement('option');
              opt.value = skill.id;
              opt.textContent = skill.name.charAt(0).toUpperCase() + skill.name.slice(1);
              skillsSelect.appendChild(opt);
            });
          }
        })
        .finally(() => {
          if (workerID) {
            loadWorkerProfile(workerID);
          }
        });

      let currentWorker = null;

      function loadWorkerProfile(id) {
        fetch(`/api/workers/${id}`)
          .then(res => (res.ok ? res.json() : null))
          .then(worker => {
            if (!worker) return;
            currentWorker = worker;

            // Set availability switch
            if (availSwitch) {
              const isAvail = Boolean(worker.is_available);
              availSwitch.setAttribute('aria-checked', String(isAvail));
              if (isAvail) {
                availSwitch.classList.add('switch--active');
                if (availStatus) availStatus.textContent = 'Available for work today';
              } else {
                availSwitch.classList.remove('switch--active');
                if (availStatus) availStatus.textContent = 'Currently unavailable for new jobs';
              }
            }

            // Fill edit form
            const bioField = document.getElementById('edit-bio');
            const locField = document.getElementById('edit-location');
            const yearsField = document.getElementById('edit-years');

            if (bioField && worker.bio) bioField.value = worker.bio;
            if (locField && worker.location_area) locField.value = worker.location_area;
            if (yearsField && typeof worker.years_experience === 'number') yearsField.value = worker.years_experience;

            if (skillsSelect && Array.isArray(worker.skills)) {
              const currentSkillIDs = worker.skills.map(s => s.id);
              Array.from(skillsSelect.options).forEach(opt => {
                opt.selected = currentSkillIDs.includes(parseInt(opt.value, 10));
              });
            }
          });
      }

      // Availability Switch Event
      if (availSwitch) {
        availSwitch.addEventListener('click', () => {
          const current = availSwitch.getAttribute('aria-checked') === 'true';
          const next = !current;
          availSwitch.setAttribute('aria-checked', String(next));
          availSwitch.classList.toggle('switch--active', next);
          if (availStatus) availStatus.textContent = 'Updating…';

          const bioVal = document.getElementById('edit-bio')?.value || currentWorker?.bio || null;
          const locVal = document.getElementById('edit-location')?.value.trim() || currentWorker?.location_area || 'Kenya';
          const yearsStr = document.getElementById('edit-years')?.value.trim();
          let yearsVal = currentWorker?.years_experience ?? null;
          if (yearsStr !== undefined && yearsStr !== '') {
            const y = parseInt(yearsStr, 10);
            if (!isNaN(y)) yearsVal = y;
          }

          // PUT /api/workers/{id}
          fetch(`/api/workers/${workerID}`, {
            method: 'PUT',
            headers: {
              'Content-Type': 'application/json'
            },
            credentials: 'same-origin',
            body: JSON.stringify({
              bio: bioVal,
              location_area: locVal,
              years_experience: yearsVal,
              is_available: next,
              skill_ids: getSelectedSkills()
            })
          })
            .then(res => {
              if (res.ok) {
                if (currentWorker) currentWorker.is_available = next;
                if (availStatus) {
                  availStatus.textContent = next ? 'Available for work today' : 'Currently unavailable for new jobs';
                }
              } else {
                // Revert
                availSwitch.setAttribute('aria-checked', String(current));
                availSwitch.classList.toggle('switch--active', current);
                if (availStatus) availStatus.textContent = 'Failed to update availability.';
              }
            })
            .catch(() => {
              availSwitch.setAttribute('aria-checked', String(current));
              availSwitch.classList.toggle('switch--active', current);
              if (availStatus) availStatus.textContent = 'Failed to update availability.';
            });
        });
      }

      function getSelectedSkills() {
        if (!skillsSelect) return currentWorker?.skills?.map(s => s.id) || [1];
        const selected = [];
        Array.from(skillsSelect.selectedOptions).forEach(opt => {
          const v = parseInt(opt.value, 10);
          if (!isNaN(v) && v > 0) selected.push(v);
        });
        if (selected.length === 0 && currentWorker && Array.isArray(currentWorker.skills) && currentWorker.skills.length > 0) {
          return currentWorker.skills.map(s => s.id);
        }
        return selected.length > 0 ? selected : [1];
      }

      // Edit Profile Form Submit
      if (editForm) {
        editForm.addEventListener('submit', e => {
          e.preventDefault();
          if (editMsg) {
            editMsg.textContent = 'Saving changes…';
            editMsg.className = 'form-alert form-alert--info';
            editMsg.hidden = false;
          }

          const bio = document.getElementById('edit-bio')?.value || null;
          const locationArea = document.getElementById('edit-location')?.value.trim() || '';
          const yearsVal = document.getElementById('edit-years')?.value.trim();
          let years = null;
          if (yearsVal !== '') {
            const y = parseInt(yearsVal, 10);
            if (!isNaN(y)) years = y;
          }
          const skillIDs = getSelectedSkills();

          const isAvail = availSwitch ? availSwitch.getAttribute('aria-checked') === 'true' : true;

          fetch(`/api/workers/${workerID}`, {
            method: 'PUT',
            headers: {
              'Content-Type': 'application/json'
            },
            credentials: 'same-origin',
            body: JSON.stringify({
              bio: bio,
              location_area: locationArea,
              years_experience: years,
              is_available: isAvail,
              skill_ids: skillIDs
            })
          })
            .then(async res => {
              const data = await res.json().catch(() => ({}));
              if (res.ok) {
                if (currentWorker) {
                  currentWorker.bio = bio;
                  currentWorker.location_area = locationArea;
                  currentWorker.years_experience = years;
                  currentWorker.is_available = isAvail;
                }
                if (editMsg) {
                  editMsg.textContent = 'Profile updated successfully!';
                  editMsg.className = 'form-alert form-alert--success';
                  editMsg.hidden = false;
                }
              } else {
                if (editMsg) {
                  editMsg.textContent = data.error || 'Failed to update profile.';
                  editMsg.className = 'form-alert form-alert--error';
                  editMsg.hidden = false;
                }
              }
            })
            .catch(() => {
              if (editMsg) {
                editMsg.textContent = 'Network error. Please try again.';
                editMsg.className = 'form-alert form-alert--error';
                editMsg.hidden = false;
              }
            });
        });
      }

      // KYC Card Management
      loadKYCStatus();

      function loadKYCStatus() {
        if (!kycCard) return;

        fetch('/api/kyc/status', {
          credentials: 'same-origin'
        })
          .then(res => (res.ok ? res.json() : null))
          .then(st => {
            if (!st) {
              renderKYCUnavailable();
              return;
            }
            renderKYCCard(st);
          })
          .catch(() => {
            renderKYCUnavailable();
          });
      }

      function renderKYCUnavailable() {
        kycCard.innerHTML = `
          <div class="kyc-status-block">
            <h3>Identity Verification</h3>
            <p style="color: #64748b; font-size: 0.95rem;">Identity verification is coming soon. You can continue offering services and connecting with clients normally.</p>
          </div>
        `;
      }

      function renderKYCCard(st) {
        if (!st.available) {
          renderKYCUnavailable();
          return;
        }

        if (st.status === 'verified') {
          const dateStr = st.verified_at ? new Date(st.verified_at).toLocaleDateString() : '';
          kycCard.innerHTML = `
            <div class="kyc-status-block kyc-status-block--verified" style="background: #f0fdf4; border: 1px solid #bbf7d0; padding: 1.5rem; border-radius: 8px;">
              <div style="display: flex; align-items: center; gap: 0.5rem; margin-bottom: 0.5rem;">
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none"><circle cx="10" cy="10" r="10" fill="#16a34a"/><path d="M6 10l3 3 5-6" stroke="#fff" stroke-width="2" stroke-linecap="round"/></svg>
                <h3 style="color: #166534; margin: 0; font-size: 1.15rem;">ID Verified</h3>
              </div>
              <p style="color: #166534; font-size: 0.95rem; margin-bottom: 0.25rem;">Your identity has been checked by an identity verification service.</p>
              ${dateStr ? `<p style="color: #475569; font-size: 0.85rem; margin: 0;">Verified on ${escapeHTML(dateStr)}</p>` : ''}
            </div>
          `;
          return;
        }

        if (st.status === 'pending') {
          kycCard.innerHTML = `
            <div class="kyc-status-block kyc-status-block--pending" style="background: #fffbeb; border: 1px solid #fef3c7; padding: 1.5rem; border-radius: 8px;">
              <h3 style="color: #b45309; margin: 0 0 0.5rem 0;">Verification in Progress</h3>
              <p style="color: #92400e; font-size: 0.95rem; margin-bottom: 1rem;">Your identity check is currently processing. This usually takes just a few moments.</p>
              <div class="loading-spinner-row" style="display: flex; align-items: center; gap: 0.5rem; color: #b45309; font-size: 0.9rem;">
                <span>Checking status…</span>
              </div>
            </div>
          `;
          startPollingKYC();
          return;
        }

        if (st.status === 'rejected' || st.status === 'expired' || st.status === 'error') {
          const canRetry = st.can_retry && st.attempts_left > 0;
          const heading = st.status === 'rejected' ? 'Verification Not Matched' : 'Verification Incomplete';
          const msg = st.status === 'expired'
            ? 'The previous verification session expired before completion. Verification is optional and your worker profile remains listed normally.'
            : 'The identity check could not be completed. Verification is optional and your worker profile remains listed normally.';
          kycCard.innerHTML = `
            <div class="kyc-status-block kyc-status-block--rejected" style="background: #fef2f2; border: 1px solid #fecaca; padding: 1.5rem; border-radius: 8px;">
              <h3 style="color: #b91c1c; margin: 0 0 0.5rem 0;">${heading}</h3>
              <p style="color: #991b1b; font-size: 0.95rem; margin-bottom: 1rem;">${msg}</p>
              ${canRetry ? `<button type="button" class="btn btn--outline" id="kyc-start-btn">Try Again (${st.attempts_left} attempts remaining today)</button>` : '<p style="color: #64748b; font-size: 0.85rem;">You have reached the maximum verification attempts for today. Please try again tomorrow.</p>'}
              <p id="kyc-err" style="color: #dc2626; font-size: 0.85rem; margin-top: 0.5rem;" hidden></p>
            </div>
          `;
          const btn = kycCard.querySelector('#kyc-start-btn');
          if (btn) btn.addEventListener('click', startKYCFlow);
          return;
        }

        // Not started
        kycCard.innerHTML = `
          <div class="kyc-status-block" style="border: 1px solid #e2e8f0; padding: 1.5rem; border-radius: 8px;">
            <h3 style="margin-top: 0; margin-bottom: 0.5rem;">Get Verified (Optional)</h3>
            <p style="color: #64748b; font-size: 0.95rem; margin-bottom: 1rem;">Verification is optional. We never collect or store your national ID numbers. A third-party KYC provider handles the check.</p>
            <div style="background: #f8fafc; border-radius: 6px; padding: 1rem; margin-bottom: 1.25rem;">
              <h4 style="margin: 0 0 0.5rem 0; font-size: 0.95rem; color: #1e293b;">Verified Worker Perks:</h4>
              <ul style="margin: 0; padding-left: 1.25rem; font-size: 0.9rem; color: #475569; line-height: 1.6;">
                <li><strong>"ID verified" badge</strong> displayed on your profile and search cards</li>
                <li><strong>Higher ranking</strong> in worker search results</li>
                <li>Appear when clients filter for <strong>"Verified only"</strong> workers</li>
              </ul>
            </div>
            <button type="button" class="btn btn--primary" id="kyc-start-btn">Start Identity Verification</button>
            <p id="kyc-err" style="color: #dc2626; font-size: 0.85rem; margin-top: 0.5rem;" hidden></p>
          </div>
        `;
        const btn = kycCard.querySelector('#kyc-start-btn');
        if (btn) btn.addEventListener('click', startKYCFlow);
      }

      function startKYCFlow() {
        const btn = kycCard.querySelector('#kyc-start-btn');
        const errEl = kycCard.querySelector('#kyc-err');
        if (btn) btn.disabled = true;

        fetch('/api/kyc/start', {
          method: 'POST',
          credentials: 'same-origin'
        })
          .then(async res => {
            const data = await res.json().catch(() => ({}));
            if (res.ok && data.redirect_url) {
              window.location.href = data.redirect_url;
              return;
            }
            if (errEl) {
              errEl.textContent = data.error || 'Failed to start verification.';
              errEl.hidden = false;
            }
            if (btn) btn.disabled = false;
          })
          .catch(() => {
            if (errEl) {
              errEl.textContent = 'Network error. Please try again.';
              errEl.hidden = false;
            }
            if (btn) btn.disabled = false;
          });
      }

      let pollTimer = null;
      let pollCount = 0;
      function startPollingKYC() {
        if (pollTimer) return;
        pollCount = 0;
        pollTimer = setInterval(() => {
          pollCount++;
          if (pollCount > 30) { // 30 * 4s = 2 minutes max
            clearInterval(pollTimer);
            pollTimer = null;
            return;
          }
          fetch('/api/kyc/status', { credentials: 'same-origin' })
            .then(res => (res.ok ? res.json() : null))
            .then(st => {
              if (st && st.status !== 'pending') {
                clearInterval(pollTimer);
                pollTimer = null;
                renderKYCCard(st);
              }
            });
        }, 4000);
      }
    }
  });
})();
