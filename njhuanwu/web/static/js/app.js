document.addEventListener('DOMContentLoaded', () => {
  const progressBar = document.getElementById('scrollProgress');
  const backTopBtn = document.getElementById('backToTop');
  const siteHeader = document.getElementById('siteHeader');

  // Scroll Progress, Sticky Header & Back-to-Top
  const onScroll = () => {
    const y = window.scrollY || document.documentElement.scrollTop;
    if (siteHeader) siteHeader.classList.toggle('is-sticky', y > 50);
    if (backTopBtn) backTopBtn.classList.toggle('show', y > 360);
    if (progressBar) {
      const h = document.documentElement.scrollHeight - window.innerHeight;
      progressBar.style.width = h > 0 ? Math.min(100, (y / h) * 100) + '%' : '0%';
    }
  };
  window.addEventListener('scroll', onScroll, { passive: true });
  onScroll();

  backTopBtn?.addEventListener('click', () => window.scrollTo({ top: 0, behavior: 'smooth' }));

  // Mobile Menu
  const menuBtn = document.getElementById('mobileMenuBtn');
  const mainNav = document.getElementById('mainNav');
  if (menuBtn && mainNav) {
    menuBtn.addEventListener('click', () => mainNav.classList.toggle('open'));
  }

  // Hero Slider with Dynamic Title / Subtitle / CTA Sync
  const slides = Array.from(document.querySelectorAll('.hero-slide'));
  const heroTitle = document.getElementById('heroDynamicTitle');
  const heroSub = document.getElementById('heroDynamicSub');
  const heroBtn = document.getElementById('heroDynamicBtn');
  if (slides.length > 1) {
    let idx = 0;
    let timer = null;
    const go = (n) => {
      idx = (n + slides.length) % slides.length;
      slides.forEach((s, i) => s.classList.toggle('active', i === idx));
      const active = slides[idx];
      if (heroTitle && active.dataset.title) heroTitle.textContent = active.dataset.title;
      if (heroSub && active.dataset.subtitle) heroSub.textContent = active.dataset.subtitle;
      if (heroBtn && active.dataset.link) heroBtn.setAttribute('href', active.dataset.link);
    };
    const stop = () => { if (timer) clearInterval(timer); };
    const start = () => { stop(); timer = setInterval(() => go(idx + 1), 6200); };
    document.getElementById('heroPrev')?.addEventListener('click', () => { go(idx - 1); start(); });
    document.getElementById('heroNext')?.addEventListener('click', () => { go(idx + 1); start(); });
    const heroEl = document.querySelector('.hero-carousel');
    heroEl?.addEventListener('mouseenter', stop);
    heroEl?.addEventListener('mouseleave', start);
    start();
  }

  // Uthan Interactive Gallery Filter Tabs
  const filterWrap = document.getElementById('galleryFilters');
  const galleryGrid = document.getElementById('galleryGrid');
  if (filterWrap && galleryGrid) {
    const btns = Array.from(filterWrap.querySelectorAll('.filter-tab-btn'));
    const tiles = Array.from(galleryGrid.querySelectorAll('.gallery-tile'));
    btns.forEach((btn) => {
      btn.addEventListener('click', () => {
        const filter = btn.dataset.filter || 'all';
        btns.forEach((b) => b.classList.toggle('active', b === btn));
        tiles.forEach((t) => {
          const match = filter === 'all' || t.dataset.cat === filter;
          t.classList.toggle('is-hidden', !match);
          if (match) t.classList.add('in-view');
        });
      });
    });
  }

  // Wastbin Two-Column Independent FAQ Accordions
  document.querySelectorAll('[data-faq-col]').forEach((col) => {
    const items = Array.from(col.querySelectorAll('.faq-item'));
    items.forEach((item) => {
      const btn = item.querySelector('.faq-q');
      const panel = item.querySelector('.faq-a');
      const icon = item.querySelector('.faq-toggle-icon');
      btn?.addEventListener('click', () => {
        const isOpen = item.classList.contains('open');
        items.forEach((other) => {
          other.classList.remove('open');
          const op = other.querySelector('.faq-a');
          const oi = other.querySelector('.faq-toggle-icon');
          if (op) op.style.maxHeight = '0px';
          if (oi) oi.textContent = '+';
        });
        if (!isOpen) {
          item.classList.add('open');
          if (panel) panel.style.maxHeight = panel.scrollHeight + 24 + 'px';
          if (icon) icon.textContent = '−';
        }
      });
    });
  });

  // Scroll Reveal Animations
  const reveals = document.querySelectorAll('.reveal');
  if ('IntersectionObserver' in window && reveals.length) {
    const io = new IntersectionObserver((entries) => {
      entries.forEach((entry) => {
        if (entry.isIntersecting) {
          entry.target.classList.add('in-view');
          io.unobserve(entry.target);
        }
      });
    }, { threshold: 0.08, rootMargin: '0px 0px -24px 0px' });
    reveals.forEach((el) => io.observe(el));
  } else {
    reveals.forEach((el) => el.classList.add('in-view'));
  }

  // Animated Number Counters
  const counters = document.querySelectorAll('[data-count]');
  if ('IntersectionObserver' in window && counters.length) {
    const cio = new IntersectionObserver((entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) return;
        const el = entry.target;
        const target = parseFloat(el.getAttribute('data-count') || '0');
        const decimals = parseInt(el.getAttribute('data-decimals') || '0', 10);
        const comma = el.getAttribute('data-comma') === '1';
        const duration = 1100;
        const start = performance.now();
        const tick = (now) => {
          const t = Math.min(1, (now - start) / duration);
          const eased = 1 - Math.pow(1 - t, 3);
          const val = target * eased;
          let txt = decimals > 0 ? val.toFixed(decimals) : Math.round(val).toString();
          if (comma) txt = Number(txt).toLocaleString('zh-CN');
          el.textContent = txt;
          if (t < 1) requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
        cio.unobserve(el);
      });
    }, { threshold: 0.25 });
    counters.forEach((el) => cio.observe(el));
  }

  // Slide-out Inquiry Drawer
  const drawer = document.getElementById('inquiryDrawer');
  const openDrawer = () => {
    drawer?.classList.add('open');
    drawer?.setAttribute('aria-hidden', 'false');
  };
  const closeDrawer = () => {
    drawer?.classList.remove('open');
    drawer?.setAttribute('aria-hidden', 'true');
  };
  document.getElementById('openDrawer')?.addEventListener('click', openDrawer);
  document.getElementById('dockConsult')?.addEventListener('click', openDrawer);
  document.querySelectorAll('.js-open-drawer').forEach((btn) => btn.addEventListener('click', openDrawer));
  document.getElementById('closeDrawer')?.addEventListener('click', closeDrawer);
  drawer?.addEventListener('click', (e) => { if (e.target === drawer) closeDrawer(); });

  // Full-Screen Search Modal
  const searchModal = document.getElementById('searchModal');
  const closeSearch = () => {
    searchModal?.classList.remove('open');
    searchModal?.setAttribute('aria-hidden', 'true');
  };
  document.getElementById('openSearch')?.addEventListener('click', () => {
    searchModal?.classList.add('open');
    searchModal?.setAttribute('aria-hidden', 'false');
    searchModal?.querySelector('input')?.focus();
  });
  document.getElementById('closeSearch')?.addEventListener('click', closeSearch);
  searchModal?.addEventListener('click', (e) => { if (e.target === searchModal) closeSearch(); });

  // Lightbox Modal
  const lightbox = document.getElementById('lightboxModal');
  const lightboxImg = document.getElementById('lightboxImg');
  if (lightbox && lightboxImg) {
    document.querySelectorAll('[data-lightbox]').forEach((el) => {
      el.addEventListener('click', (e) => {
        e.preventDefault();
        const src = el.getAttribute('data-lightbox') || el.getAttribute('src');
        if (src) { lightboxImg.src = src; lightbox.classList.add('open'); }
      });
    });
    lightbox.addEventListener('click', () => lightbox.classList.remove('open'));
  }

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      closeDrawer();
      closeSearch();
      lightbox?.classList.remove('open');
    }
  });

  // Responsive Table Wrapper
  document.querySelectorAll('.prose table').forEach((tbl) => {
    if (!tbl.parentElement?.classList.contains('table-wrap')) {
      const wrap = document.createElement('div');
      wrap.className = 'table-wrap';
      tbl.parentNode.insertBefore(wrap, tbl);
      wrap.appendChild(tbl);
    }
  });

  // AJAX Guestbook Form
  document.querySelectorAll('.js-guestbook-form').forEach((form) => {
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const fb = form.querySelector('.gb-feedback');
      const btn = form.querySelector('button[type="submit"]');
      if (btn) btn.disabled = true;
      if (fb) { fb.textContent = '正在提交...'; fb.className = 'gb-feedback'; }
      try {
        const body = new URLSearchParams(new FormData(form));
        const res = await fetch('/api/guestbook', {
          method: 'POST',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body,
        });
        const data = await res.json();
        if (data.ok) {
          if (fb) { fb.textContent = data.message || '提交成功！'; fb.className = 'gb-feedback ok'; }
          form.reset();
        } else {
          if (fb) { fb.textContent = data.message || '提交失败'; fb.className = 'gb-feedback err'; }
        }
      } catch {
        if (fb) { fb.textContent = '网络异常，请稍后重试'; fb.className = 'gb-feedback err'; }
      } finally {
        if (btn) btn.disabled = false;
      }
    });
  });
});
