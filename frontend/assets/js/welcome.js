/**
   TrustWera Welcome Page Logic (assets/js/welcome.js)
   Lively, accessible, framework-free interactions.
 */
(function () {
  'use strict';

  const prefersReduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // 1. SCROLL PROGRESS & HEADER SHRINK
  function initScrollTracking() {
    const progressBar = document.querySelector('.scroll-progress');
    const header = document.querySelector('.site-header');
    const hero = document.querySelector('.welcome-hero');
    const mobileCta = document.querySelector('.sticky-mobile-cta');

    function onScroll() {
      const scrollY = window.scrollY || window.pageYOffset;
      const docHeight = document.documentElement.scrollHeight - window.innerHeight;

      // Progress bar
      if (progressBar && docHeight > 0) {
        const pct = Math.min(100, Math.max(0, (scrollY / docHeight) * 100));
        progressBar.style.width = pct + '%';
      }

      // Header shrink
      if (header) {
        if (scrollY > 30) {
          header.classList.add('site-header--shrink');
        } else {
          header.classList.remove('site-header--shrink');
        }
      }

      // Mobile sticky CTA bar (show when scrolled past hero)
      if (mobileCta && hero) {
        const heroBottom = hero.offsetTop + hero.offsetHeight;
        if (scrollY > heroBottom - 80) {
          mobileCta.classList.add('sticky-mobile-cta--visible');
        } else {
          mobileCta.classList.remove('sticky-mobile-cta--visible');
        }
      }
    }

    window.addEventListener('scroll', onScroll, { passive: true });
    onScroll();
  }

  // 2. ROTATING HEADLINE WORD
  function initRotatingHeadline() {
    const wordEl = document.querySelector('.welcome-hero__rotating-word');
    if (!wordEl || prefersReduced) return;

    const words = [
      'electrician',
      'plumber',
      'carpenter',
      'painter',
      'mechanic',
      'cleaner',
      'gardener',
      'security guard'
    ];
    let currentIndex = 0;

    setInterval(() => {
      wordEl.classList.add('welcome-hero__rotating-word--animating');
      setTimeout(() => {
        currentIndex = (currentIndex + 1) % words.length;
        wordEl.textContent = words[currentIndex];
        wordEl.classList.remove('welcome-hero__rotating-word--animating');
      }, 250);
    }, 2800);
  }

  // 3. POINTER TILT & FLOATING CHIP PARALLAX
  function initHeroVisualEffects() {
    if (prefersReduced || !window.matchMedia('(hover: hover) and (pointer: fine)').matches) {
      return;
    }

    const hero = document.querySelector('.welcome-hero');
    const card = document.querySelector('.welcome-hero__card');
    const chips = document.querySelectorAll('.floating-chip');

    if (!hero || !card) return;

    hero.addEventListener('mousemove', e => {
      const rect = card.getBoundingClientRect();
      const x = e.clientX - rect.left - rect.width / 2;
      const y = e.clientY - rect.top - rect.height / 2;

      // Card tilt: max 10 deg
      const rotX = Math.max(-10, Math.min(10, -y / 15));
      const rotY = Math.max(-10, Math.min(10, x / 15));
      card.style.transform = `rotateX(${rotX}deg) rotateY(${rotY}deg)`;

      // Chip gentle parallax
      chips.forEach((chip, i) => {
        const factor = (i + 1) * 6;
        const tx = Math.max(-15, Math.min(15, (x / factor)));
        const ty = Math.max(-15, Math.min(15, (y / factor)));
        chip.style.transform = `translate(${tx}px, ${ty}px)`;
      });
    });

    hero.addEventListener('mouseleave', () => {
      card.style.transform = 'rotateX(0deg) rotateY(0deg)';
      chips.forEach(chip => {
        chip.style.transform = 'translate(0px, 0px)';
      });
    });
  }

  // 4. AUDIENCE TOGGLE
  function initAudienceToggle() {
    const btnHelp = document.getElementById('audience-btn-help');
    const btnServices = document.getElementById('audience-btn-services');
    const panelHelp = document.getElementById('audience-help-panel');
    const panelServices = document.getElementById('audience-services-panel');

    if (!btnHelp || !btnServices || !panelHelp || !panelServices) return;

    function setAudience(type) {
      if (type === 'help') {
        btnHelp.classList.add('audience-toggle__btn--active');
        btnHelp.setAttribute('aria-selected', 'true');
        btnServices.classList.remove('audience-toggle__btn--active');
        btnServices.setAttribute('aria-selected', 'false');
        panelHelp.hidden = false;
        panelServices.hidden = true;
      } else {
        btnServices.classList.add('audience-toggle__btn--active');
        btnServices.setAttribute('aria-selected', 'true');
        btnHelp.classList.remove('audience-toggle__btn--active');
        btnHelp.setAttribute('aria-selected', 'false');
        panelServices.hidden = false;
        panelHelp.hidden = true;
      }
    }

    btnHelp.addEventListener('click', () => setAudience('help'));
    btnServices.addEventListener('click', () => setAudience('services'));
  }

  // 5. TRADE EXPLORER & STATS DATA
  const TRADES_DATA = {
    electrician: {
      name: 'Electricians',
      icon: '⚡',
      desc: 'Wiring installations, circuit repair, lighting, generator hookups, and electrical fault diagnostics.',
      slug: 'electrician'
    },
    plumber: {
      name: 'Plumbers',
      icon: '🔧',
      desc: 'Pipe leak repairs, drainage clearing, tap & toilet installations, water pump & heater servicing.',
      slug: 'plumber'
    },
    carpenter: {
      name: 'Carpenters',
      icon: '🪚',
      desc: 'Custom furniture, roof trusses, door & lock fitting, cabinetry, wood restoration, and repairs.',
      slug: 'carpenter'
    },
    painter: {
      name: 'Painters',
      icon: '🎨',
      desc: 'Interior & exterior wall painting, wood finishing, textured coatings, skimming, and waterproof sealing.',
      slug: 'painter'
    },
    mechanic: {
      name: 'Mechanics',
      icon: '🚗',
      desc: 'Vehicle servicing, brake repairs, engine diagnostics, suspension work, and roadside assistance.',
      slug: 'mechanic'
    },
    cleaner: {
      name: 'Cleaners',
      icon: '✨',
      desc: 'Deep home cleaning, compound sweeping, move-in preparation, sofa shampooing, and laundry support.',
      slug: 'cleaner'
    },
    gardener: {
      name: 'Gardeners',
      icon: '🌿',
      desc: 'Lawn mowing, tree trimming, hedge shaping, garden layout, weed control, and landscaping care.',
      slug: 'gardener'
    },
    security: {
      name: 'Security Guards',
      icon: '🛡️',
      desc: 'Residential gate guarding, event security, perimeter monitoring, access logging, and daytime watch.',
      slug: 'security'
    }
  };

  let globalTradeCounts = {};

  function initTradeExplorer() {
    const pills = document.querySelectorAll('.trade-pill');
    const titleEl = document.getElementById('trade-preview-title');
    const descEl = document.getElementById('trade-preview-desc');
    const countEl = document.getElementById('trade-preview-count');
    const ctaEl = document.getElementById('trade-preview-cta');

    if (!pills.length || !titleEl || !descEl || !ctaEl) return;

    function selectTrade(tradeSlug) {
      const data = TRADES_DATA[tradeSlug];
      if (!data) return;

      pills.forEach(pill => {
        const isMatch = pill.getAttribute('data-trade') === tradeSlug;
        pill.classList.toggle('trade-pill--active', isMatch);
        pill.setAttribute('aria-selected', String(isMatch));
      });

      titleEl.textContent = `${data.icon} ${data.name}`;
      descEl.textContent = data.desc;
      ctaEl.href = `workers/?trade=${encodeURIComponent(data.slug)}`;
      ctaEl.textContent = `Find ${data.name} →`;

      if (countEl) {
        const count = globalTradeCounts[tradeSlug];
        if (typeof count === 'number' && count > 0) {
          countEl.textContent = `${count} ${count === 1 ? 'worker' : 'workers'} available`;
          countEl.hidden = false;
        } else {
          countEl.hidden = true;
        }
      }
    }

    pills.forEach(pill => {
      pill.addEventListener('click', () => {
        const slug = pill.getAttribute('data-trade');
        selectTrade(slug);
      });
    });

    // Default selection
    selectTrade('electrician');
  }

  // Fetch real workers data to power trade counts & stats strip
  function fetchWorkersData() {
    fetch('/api/workers')
      .then(res => (res.ok ? res.json() : null))
      .then(workers => {
        if (!Array.isArray(workers) || workers.length === 0) {
          hideStatsStrip();
          return;
        }

        // 1. Calculate trade counts
        const counts = {};
        const uniqueTrades = new Set();
        let verifiedCount = 0;

        workers.forEach(w => {
          if (w.is_verified) verifiedCount++;
          if (Array.isArray(w.skills)) {
            w.skills.forEach(s => {
              const slug = (s.name || '').toLowerCase().trim();
              counts[slug] = (counts[slug] || 0) + 1;
              uniqueTrades.add(slug);
            });
          }
        });

        globalTradeCounts = counts;

        // Refresh active trade preview count
        const activePill = document.querySelector('.trade-pill--active');
        if (activePill) {
          const currentSlug = activePill.getAttribute('data-trade');
          const countEl = document.getElementById('trade-preview-count');
          if (countEl && counts[currentSlug]) {
            countEl.textContent = `${counts[currentSlug]} ${counts[currentSlug] === 1 ? 'worker' : 'workers'} available`;
            countEl.hidden = false;
          }
        }

        // 2. Animate stats strip
        initStatsStrip(workers.length, uniqueTrades.size, verifiedCount);
      })
      .catch(() => {
        hideStatsStrip();
      });
  }

  function hideStatsStrip() {
    const strip = document.querySelector('.stats-strip');
    if (strip) strip.hidden = true;
  }

  function initStatsStrip(totalWorkers, totalTrades, totalVerified) {
    const strip = document.querySelector('.stats-strip');
    if (!strip) return;

    if (totalWorkers === 0) {
      strip.hidden = true;
      return;
    }

    strip.hidden = false;

    const elWorkers = document.getElementById('stat-workers');
    const elTrades = document.getElementById('stat-trades');
    const elVerified = document.getElementById('stat-verified');

    let animated = false;

    function runCountUp() {
      if (animated) return;
      animated = true;

      animateNumber(elWorkers, totalWorkers);
      animateNumber(elTrades, totalTrades);
      animateNumber(elVerified, totalVerified);
    }

    if (prefersReduced) {
      if (elWorkers) elWorkers.textContent = totalWorkers;
      if (elTrades) elTrades.textContent = totalTrades;
      if (elVerified) elVerified.textContent = totalVerified;
      return;
    }

    const observer = new IntersectionObserver(entries => {
      entries.forEach(entry => {
        if (entry.isIntersecting) {
          runCountUp();
          observer.disconnect();
        }
      });
    }, { threshold: 0.3 });

    observer.observe(strip);
  }

  function animateNumber(element, target) {
    if (!element) return;
    const duration = 1200;
    const startTime = performance.now();

    function update(now) {
      const elapsed = now - startTime;
      const progress = Math.min(1, elapsed / duration);
      // Ease out cubic
      const ease = 1 - Math.pow(1 - progress, 3);
      const val = Math.floor(ease * target);
      element.textContent = val;
      if (progress < 1) {
        requestAnimationFrame(update);
      } else {
        element.textContent = target;
      }
    }

    requestAnimationFrame(update);
  }

  // 6. "WHY GET VERIFIED" PERK CARDS INTERACTION
  function initPerkCards() {
    const cards = document.querySelectorAll('.perk-card');
    cards.forEach(card => {
      card.addEventListener('click', () => {
        card.classList.toggle('is-flipped');
      });
      card.addEventListener('keydown', e => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          card.classList.toggle('is-flipped');
        }
      });
    });
  }

  // 7. SCROLL REVEALS
  function initScrollReveals() {
    if (prefersReduced) return;

    const reveals = document.querySelectorAll('.reveal-on-scroll');
    if (!reveals.length || !('IntersectionObserver' in window)) return;

    const observer = new IntersectionObserver((entries, obs) => {
      entries.forEach(entry => {
        if (entry.isIntersecting) {
          entry.target.classList.add('reveal-on-scroll--visible');
          obs.unobserve(entry.target);
        }
      });
    }, { threshold: 0.15 });

    reveals.forEach(el => observer.observe(el));
  }

  // DOMContentLoaded initialization
  document.addEventListener('DOMContentLoaded', () => {
    initScrollTracking();
    initRotatingHeadline();
    initHeroVisualEffects();
    initAudienceToggle();
    initTradeExplorer();
    initPerkCards();
    initScrollReveals();
    fetchWorkersData();
  });
})();
