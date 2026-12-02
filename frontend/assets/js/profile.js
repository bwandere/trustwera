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

  function getWorkerID() {
    const urlParams = new URLSearchParams(window.location.search);
    const qId = urlParams.get('id');
    if (qId) return qId;

    const parts = window.location.pathname.split('/').filter(Boolean);
    const last = parts[parts.length - 1];
    if (last && /^\d+$/.test(last)) {
      return last;
    }
    return '';
  }

  document.addEventListener('DOMContentLoaded', () => {
    const workerID = getWorkerID();
    const loadingEl = document.getElementById('profile-loading');
    const errorEl = document.getElementById('profile-error');
    const contentEl = document.getElementById('profile-content');

    if (!workerID) {
      if (loadingEl) loadingEl.hidden = true;
      if (errorEl) {
        errorEl.hidden = false;
        errorEl.querySelector('p').textContent = 'No worker specified.';
      }
      return;
    }

    fetch(`/api/workers/${workerID}`)
      .then(async res => {
        if (!res.ok) {
          throw new Error('Worker not found');
        }
        return res.json();
      })
      .then(worker => {
        if (loadingEl) loadingEl.hidden = true;
        if (contentEl) {
          contentEl.hidden = false;
          renderProfile(worker);
        }
      })
      .catch(() => {
        if (loadingEl) loadingEl.hidden = true;
        if (errorEl) {
          errorEl.hidden = false;
        }
      });

    function renderProfile(worker) {
      const name = worker.full_name || 'Worker';
      document.title = `${name} — TrustWera`;

      const avatarEl = document.getElementById('profile-avatar');
      if (avatarEl) {
        if (worker.profile_photo_url) {
          avatarEl.innerHTML = `<img src="${escapeHTML(worker.profile_photo_url)}" alt="${escapeHTML(name)}" style="width: 100px; height: 100px; border-radius: 50%; object-fit: cover;">`;
        } else {
          const initials = name.trim().split(/\s+/).map(p => p[0]).slice(0, 2).join('').toUpperCase();
          avatarEl.innerHTML = `<div style="width: 100px; height: 100px; border-radius: 50%; background: #1e3a8a; color: white; display: flex; align-items: center; justify-content: center; font-size: 2rem; font-weight: 600;">${escapeHTML(initials)}</div>`;
        }
      }

      const nameEl = document.getElementById('profile-name');
      if (nameEl) nameEl.textContent = name;

      const badgeContainer = document.getElementById('profile-verified-badge');
      if (badgeContainer) {
        if (worker.is_verified) {
          badgeContainer.innerHTML = `<span class="badge badge--verified" title="Identity checked by an identity verification service" style="background: #ecfdf5; color: #047857; padding: 4px 10px; border-radius: 12px; font-size: 0.85rem; font-weight: 600; display: inline-flex; align-items: center; gap: 4px;">
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none"><path d="M10 3L4.5 8.5L2 6" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>
            ID Verified
          </span>`;
        } else {
          badgeContainer.innerHTML = '';
        }
      }

      const locEl = document.getElementById('profile-location');
      if (locEl) locEl.textContent = worker.location_area || 'Kenya';

      const expEl = document.getElementById('profile-experience');
      if (expEl) {
        if (typeof worker.years_experience === 'number' && worker.years_experience >= 0) {
          expEl.textContent = `${worker.years_experience} years experience`;
        } else {
          expEl.textContent = 'Experience on request';
        }
      }

      const availEl = document.getElementById('profile-availability');
      if (availEl) {
        if (worker.is_available) {
          availEl.textContent = 'Available today';
          availEl.style.color = '#16a34a';
        } else {
          availEl.textContent = 'Currently unavailable';
          availEl.style.color = '#94a3b8';
        }
      }

      const skillsEl = document.getElementById('profile-skills');
      if (skillsEl && Array.isArray(worker.skills)) {
        skillsEl.innerHTML = worker.skills
          .map(s => `<span class="chip" style="background: #f1f5f9; padding: 4px 10px; border-radius: 6px; font-size: 0.85rem;">${escapeHTML(s.name)}</span>`)
          .join(' ');
      }

      const bioEl = document.getElementById('profile-bio');
      if (bioEl) {
        bioEl.textContent = worker.bio || 'No detailed bio provided yet.';
      }

      // Contact reveal button
      const contactBtn = document.getElementById('reveal-contact-btn');
      const contactSection = document.getElementById('contact-details-section');

      if (contactBtn && contactSection) {
        contactBtn.addEventListener('click', () => {
          contactBtn.disabled = true;
          contactBtn.textContent = 'Fetching contact info…';

          fetch(`/api/workers/${workerID}/contact`, {
            credentials: 'same-origin'
          })
            .then(async res => {
              if (res.status === 401) {
                const nextPath = encodeURIComponent(window.location.pathname + window.location.search);
                contactSection.innerHTML = `
                  <div style="background: #fffbeb; border: 1px solid #fef3c7; padding: 1.25rem; border-radius: 8px; margin-top: 1rem;">
                    <p style="color: #92400e; font-weight: 500; margin-top: 0; margin-bottom: 0.75rem;">Sign in to see contact details</p>
                    <p style="color: #b45309; font-size: 0.9rem; margin-bottom: 1rem;">You must be signed in to direct contact numbers and WhatsApp links.</p>
                    <div style="display: flex; gap: 0.75rem; flex-wrap: wrap;">
                      <a href="../login/?next=${nextPath}" class="btn btn--primary btn--small">Sign In</a>
                      <a href="../register/?next=${nextPath}" class="btn btn--outline btn--small">Register</a>
                    </div>
                  </div>
                `;
                contactBtn.hidden = true;
                return;
              }

              if (!res.ok) {
                throw new Error('Contact unavailable');
              }

              const contact = await res.json();
              contactSection.innerHTML = `
                <div style="background: #f0fdf4; border: 1px solid #bbf7d0; padding: 1.25rem; border-radius: 8px; margin-top: 1rem;">
                  <h3 style="color: #166534; margin: 0 0 0.75rem 0; font-size: 1.1rem;">Direct Contact</h3>
                  <div style="display: flex; flex-direction: column; gap: 0.5rem; margin-bottom: 1rem;">
                    <p style="margin: 0; font-size: 1.05rem; font-weight: 600;">
                      <a href="tel:${escapeHTML(contact.phone)}" style="color: #15803d; text-decoration: none;">📞 ${escapeHTML(contact.phone)}</a>
                    </p>
                  </div>
                  ${contact.whatsapp_url ? `
                    <a href="${escapeHTML(contact.whatsapp_url)}" target="_blank" rel="noopener noreferrer" class="btn btn--primary" style="background: #25d366; border-color: #25d366; color: white;">
                      Chat on WhatsApp
                    </a>
                  ` : ''}
                </div>
              `;
              contactBtn.hidden = true;
            })
            .catch(() => {
              contactBtn.disabled = false;
              contactBtn.textContent = 'View Contact Details';
              alert('Could not retrieve contact details right now. Please try again.');
            });
        });
      }
    }
  });
})();
