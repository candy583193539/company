/* ==========================================================================
   南京经源环境服务有限公司 — Interactive Engine & Animations
   ========================================================================== */
(function () {
  'use strict';

  /* ------------------------------------------------------------------------
     1. Scroll Progress, Sticky Header & Back-to-Top
     ------------------------------------------------------------------------ */
  const progressEl = document.getElementById('scrollProgress');
  const headerEl = document.getElementById('siteHeader');
  const backTopBtn = document.getElementById('backToTop');

  function onScroll() {
    const scrollY = window.scrollY || window.pageYOffset;
    const docH = document.documentElement.scrollHeight - window.innerHeight;
    if (progressEl && docH > 0) {
      progressEl.style.width = Math.min(100, (scrollY / docH) * 100) + '%';
    }
    if (headerEl) {
      headerEl.classList.toggle('is-scrolled', scrollY > 60);
    }
    if (backTopBtn) {
      backTopBtn.classList.toggle('is-visible', scrollY > 420);
    }
  }
  window.addEventListener('scroll', onScroll, { passive: true });
  onScroll();

  if (backTopBtn) {
    backTopBtn.addEventListener('click', function () {
      window.scrollTo({ top: 0, behavior: 'smooth' });
    });
  }

  /* ------------------------------------------------------------------------
     2. Search Overlay, Mobile Drawer, Inquiry Drawer & Smart Island Modal
     ------------------------------------------------------------------------ */
  const searchOverlay = document.getElementById('searchOverlay');
  const searchInput = document.getElementById('searchOverlayInput');
  document.querySelectorAll('[data-open-search]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (!searchOverlay) return;
      searchOverlay.classList.add('is-open');
      setTimeout(function () { if (searchInput) searchInput.focus(); }, 180);
    });
  });
  document.querySelectorAll('[data-close-search]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (searchOverlay) searchOverlay.classList.remove('is-open');
    });
  });

  const mobileDrawer = document.getElementById('mobileDrawer');
  document.querySelectorAll('[data-open-mobile]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (mobileDrawer) mobileDrawer.classList.add('is-open');
    });
  });
  document.querySelectorAll('[data-close-mobile]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (mobileDrawer) mobileDrawer.classList.remove('is-open');
    });
  });

  const inquiryDrawer = document.getElementById('inquiryDrawer');
  const inquiryMsgEl = document.getElementById('inquiryDrawerMsg');
  function openInquiryDrawer(prefillText) {
    if (!inquiryDrawer) return;
    inquiryDrawer.classList.add('is-open');
    if (prefillText && inquiryMsgEl) {
      inquiryMsgEl.value = prefillText;
    }
  }
  document.querySelectorAll('[data-open-inquiry]').forEach(function (btn) {
    btn.addEventListener('click', function (e) {
      e.preventDefault();
      var preset = btn.getAttribute('data-inquiry-preset') || '';
      openInquiryDrawer(preset);
    });
  });
  document.querySelectorAll('[data-close-inquiry]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (inquiryDrawer) inquiryDrawer.classList.remove('is-open');
    });
  });

  const smartModal = document.getElementById('smartModal');
  document.querySelectorAll('[data-open-smart]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (smartModal) smartModal.classList.add('is-open');
    });
  });
  document.querySelectorAll('[data-close-smart]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      if (smartModal) smartModal.classList.remove('is-open');
    });
  });

  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') {
      if (searchOverlay) searchOverlay.classList.remove('is-open');
      if (mobileDrawer) mobileDrawer.classList.remove('is-open');
      if (inquiryDrawer) inquiryDrawer.classList.remove('is-open');
      if (smartModal) smartModal.classList.remove('is-open');
      if (lightbox) lightbox.classList.remove('is-open');
    }
  });

  /* ------------------------------------------------------------------------
     3. Hero Full-Bleed Slider
     ------------------------------------------------------------------------ */
  const heroSlider = document.getElementById('heroSlider');
  if (heroSlider) {
    const slides = heroSlider.querySelectorAll('.hero-slide');
    const dots = heroSlider.querySelectorAll('.hero-dot-btn');
    const prevBtn = heroSlider.querySelector('[data-hero-prev]');
    const nextBtn = heroSlider.querySelector('[data-hero-next]');
    let idx = 0;
    let timer = null;

    function goSlide(n) {
      idx = (n + slides.length) % slides.length;
      slides.forEach(function (s, i) { s.classList.toggle('is-active', i === idx); });
      dots.forEach(function (d, i) { d.classList.toggle('is-active', i === idx); });
    }
    function startAuto() {
      stopAuto();
      timer = setInterval(function () { goSlide(idx + 1); }, 6200);
    }
    function stopAuto() { if (timer) clearInterval(timer); }

    if (prevBtn) prevBtn.addEventListener('click', function () { goSlide(idx - 1); startAuto(); });
    if (nextBtn) nextBtn.addEventListener('click', function () { goSlide(idx + 1); startAuto(); });
    dots.forEach(function (dot, i) {
      dot.addEventListener('click', function () { goSlide(i); startAuto(); });
    });
    heroSlider.addEventListener('mouseenter', stopAuto);
    heroSlider.addEventListener('mouseleave', startAuto);
    startAuto();
  }

  /* ------------------------------------------------------------------------
     4. Scroll Reveal (with Curtain & Stagger) + Animated CountUp Numbers
     ------------------------------------------------------------------------ */
  const revealEls = document.querySelectorAll('.reveal, .reveal-curtain, .stagger-group');
  function revealInViewport() {
    const vh = window.innerHeight || 800;
    revealEls.forEach(function (el) {
      if (el.classList.contains('is-visible')) return;
      const r = el.getBoundingClientRect();
      if (r.top < vh * 0.96 && r.bottom > 0) {
        el.classList.add('is-visible');
      }
    });
  }
  if ('IntersectionObserver' in window && revealEls.length) {
    const io = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (entry.isIntersecting) {
          entry.target.classList.add('is-visible');
          io.unobserve(entry.target);
        }
      });
    }, { threshold: 0.02, rootMargin: '0px 0px -20px 0px' });
    revealEls.forEach(function (el) { io.observe(el); });
    window.addEventListener('scroll', revealInViewport, { passive: true });
    revealInViewport();
  } else {
    revealEls.forEach(function (el) { el.classList.add('is-visible'); });
  }

  /* ------------------------------------------------------------------------
     4B. 60fps Scroll-Linked Parallax & Hero Mouse Depth Engine
     ------------------------------------------------------------------------ */
  const prefersReduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  if (!prefersReduced) {
    const parallaxEls = document.querySelectorAll('[data-parallax]');
    const heroBgs = document.querySelectorAll('.hero-bg');
    const maskedTitle = document.querySelector('.display-masked-title');
    const giantDrift = document.querySelector('.process-giant-text');
    let ticking = false;

    function updateParallax() {
      ticking = false;
      const vh = window.innerHeight || 800;
      const sy = window.scrollY || window.pageYOffset;

      // 1. Hero background depth parallax
      if (heroBgs.length && sy < vh * 1.2) {
        const yOff = Math.round(sy * 0.28);
        heroBgs.forEach(function (bg) {
          bg.style.backgroundPosition = 'center calc(50% + ' + yOff + 'px)';
        });
      }

      // 2. Generic vertical parallax elements (cards, images, watermarks)
      parallaxEls.forEach(function (el) {
        const rect = el.getBoundingClientRect();
        if (rect.bottom < -120 || rect.top > vh + 120) return;
        const speed = parseFloat(el.getAttribute('data-parallax')) || 0.12;
        const centerOffset = (rect.top + rect.height / 2) - vh / 2;
        const shift = Math.max(-56, Math.min(56, centerOffset * speed));
        el.style.transform = 'translate3d(0, ' + shift.toFixed(1) + 'px, 0)';
      });

      // 3. Living window parallax inside giant masked "JINGYUAN" typography
      if (maskedTitle) {
        const r = maskedTitle.getBoundingClientRect();
        if (r.bottom > 0 && r.top < vh) {
          const pct = Math.max(0, Math.min(100, ((vh - r.top) / (vh + r.height)) * 100));
          maskedTitle.style.backgroundPosition = '50% ' + pct.toFixed(1) + '%';
        }
      }

      // 4. Horizontal kinetic drift on giant outlined "GREEN ISLAND" text
      if (giantDrift) {
        const r = giantDrift.getBoundingClientRect();
        if (r.bottom > 0 && r.top < vh) {
          const progress = ((vh - r.top) / (vh + r.height)) - 0.5;
          giantDrift.style.transform = 'translate3d(' + (progress * 72).toFixed(1) + 'px, 0, 0)';
        }
      }
    }

    window.addEventListener('scroll', function () {
      if (!ticking) {
        ticking = true;
        requestAnimationFrame(updateParallax);
      }
    }, { passive: true });
    updateParallax();

    // Hero mouse-tracking depth parallax on orbital visual & floating badges
    if (heroSlider && window.innerWidth > 960) {
      heroSlider.addEventListener('mousemove', function (e) {
        const rect = heroSlider.getBoundingClientRect();
        const nx = (e.clientX - rect.left) / rect.width - 0.5;
        const ny = (e.clientY - rect.top) / rect.height - 0.5;
        heroSlider.querySelectorAll('.hero-slide.is-active .orbital-ring').forEach(function (ring) {
          ring.style.marginLeft = (nx * 18).toFixed(1) + 'px';
          ring.style.marginTop = (ny * 14).toFixed(1) + 'px';
        });
        heroSlider.querySelectorAll('.hero-slide.is-active .orbital-node').forEach(function (node, i) {
          const depth = (i + 1) * 10;
          node.style.transform = 'translate3d(' + (-nx * depth).toFixed(1) + 'px, ' + (-ny * depth).toFixed(1) + 'px, 0)';
        });
      });
    }
  }

  const countEls = document.querySelectorAll('[data-count]');
  if ('IntersectionObserver' in window && countEls.length) {
    const cio = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        const el = entry.target;
        const target = parseInt(el.getAttribute('data-count'), 10) || 0;
        const duration = 1300;
        const start = performance.now();
        function tick(now) {
          const p = Math.min(1, (now - start) / duration);
          const eased = 1 - Math.pow(1 - p, 3);
          el.textContent = Math.round(target * eased).toLocaleString('zh-CN');
          if (p < 1) requestAnimationFrame(tick);
        }
        requestAnimationFrame(tick);
        cio.unobserve(el);
      });
    }, { threshold: 0.35 });
    countEls.forEach(function (el) { cio.observe(el); });
  }

  /* ------------------------------------------------------------------------
     5. Draggable Horizontal Timeline Carousel
     ------------------------------------------------------------------------ */
  const timelineTrack = document.getElementById('timelineTrack');
  if (timelineTrack) {
    let isDown = false, startX = 0, scrollLeft = 0;
    timelineTrack.addEventListener('mousedown', function (e) {
      isDown = true;
      timelineTrack.classList.add('is-dragging');
      startX = e.pageX - timelineTrack.offsetLeft;
      scrollLeft = timelineTrack.scrollLeft;
    });
    window.addEventListener('mouseup', function () {
      isDown = false;
      timelineTrack.classList.remove('is-dragging');
    });
    timelineTrack.addEventListener('mousemove', function (e) {
      if (!isDown) return;
      e.preventDefault();
      const x = e.pageX - timelineTrack.offsetLeft;
      timelineTrack.scrollLeft = scrollLeft - (x - startX) * 1.4;
    });

    const tlPrev = document.getElementById('timelinePrev');
    const tlNext = document.getElementById('timelineNext');
    if (tlPrev) tlPrev.addEventListener('click', function () {
      timelineTrack.scrollBy({ left: -340, behavior: 'smooth' });
    });
    if (tlNext) tlNext.addEventListener('click', function () {
      timelineTrack.scrollBy({ left: 340, behavior: 'smooth' });
    });
  }

  /* ------------------------------------------------------------------------
     6. Signature Process Pills Interactive Switcher (Smooth Crossfade)
     ------------------------------------------------------------------------ */
  const processPills = document.querySelectorAll('.process-pill');
  const processDetailTitle = document.getElementById('processDetailTitle');
  const processDetailDesc = document.getElementById('processDetailDesc');
  const processDetailBox = processDetailTitle ? processDetailTitle.parentElement : null;
  if (processPills.length && processDetailTitle && processDetailDesc) {
    processPills.forEach(function (pill) {
      function activate() {
        if (pill.classList.contains('is-active')) return;
        processPills.forEach(function (p) { p.classList.remove('is-active'); });
        pill.classList.add('is-active');
        if (processDetailBox) {
          processDetailBox.classList.add('is-switching');
          setTimeout(function () {
            processDetailTitle.textContent = pill.getAttribute('data-step-title') || '';
            processDetailDesc.textContent = pill.getAttribute('data-step-desc') || '';
            processDetailBox.classList.remove('is-switching');
          }, 150);
        } else {
          processDetailTitle.textContent = pill.getAttribute('data-step-title') || '';
          processDetailDesc.textContent = pill.getAttribute('data-step-desc') || '';
        }
      }
      pill.addEventListener('click', activate);
      pill.addEventListener('mouseenter', activate);
    });
  }

  /* ------------------------------------------------------------------------
     7. Interactive 29-Category Approved Hazardous Waste Directory
     ------------------------------------------------------------------------ */
  const HW_DATA = [
    { code: 'HW08', name: '废矿物油与含矿物油废物', examples: '废机油、废润滑油、废液压油、废乳化油渣、含油抹布', tags: ['4s', 'factory'], label: '4S店/工业高频' },
    { code: 'HW49', name: '其他废物', examples: '废活性炭、沾染危废的包装桶/手套、实验室废试剂瓶、废铅酸电池', tags: ['4s', 'lab', 'factory', 'pharma'], label: '全行业高频' },
    { code: 'HW12', name: '染料、涂料废物', examples: '废油漆桶、漆渣、喷漆房过滤棉、废油墨与涂料残渣', tags: ['4s', 'factory'], label: '喷涂/汽修高频' },
    { code: 'HW06', name: '废有机溶剂与含有机溶剂废物', examples: '废清洗剂、废稀释剂、实验室废有机溶剂、废酒精/丙酮', tags: ['lab', 'factory', 'pharma'], label: '实验室/化工' },
    { code: 'HW09', name: '油/水、烃/水混合物或乳化液', examples: '机加工废切削液、废乳化液、油水分离废液', tags: ['factory', '4s'], label: '机械加工高频' },
    { code: 'HW02', name: '医药废物', examples: '化学合成原料药及制剂生产废物、医药研发废液', tags: ['pharma', 'lab'], label: '医药研发' },
    { code: 'HW03', name: '废药物、药品', examples: '过期、失效、变质或淘汰的化学药品与试剂', tags: ['pharma', 'lab'], label: '医药/高校' },
    { code: 'HW17', name: '表面处理废物', examples: '电镀污泥、酸洗废液、磷化渣、表面处理槽渣', tags: ['factory'], label: '工业制造' },
    { code: 'HW34', name: '废酸', examples: '硫酸、盐酸、硝酸等工业及实验室废酸液', tags: ['lab', 'factory'], label: '实验室/制造' },
    { code: 'HW35', name: '废碱', examples: '氢氧化钠、清洗废碱液、蚀刻废碱', tags: ['lab', 'factory'], label: '实验室/制造' },
    { code: 'HW13', name: '有机树脂类废物', examples: '废胶粘剂、废环氧树脂、废离子交换树脂', tags: ['factory'], label: '工业制造' },
    { code: 'HW31', name: '含铅废物', examples: '废铅蓄电池、含铅焊渣与废铅膏', tags: ['4s', 'factory'], label: '4S店/制造' },
    { code: 'HW29', name: '含汞废物', examples: '废荧光灯管、含汞温度计及实验室含汞废液', tags: ['lab', 'pharma'], label: '高校/医药' },
    { code: 'HW05', name: '木材防腐剂废物', examples: '含木材防腐剂的废渣与废水处理污泥', tags: ['factory'], label: '工业制造' },
    { code: 'HW16', name: '感光材料废物', examples: '废显影液、废定影液、废胶片与相纸', tags: ['lab', 'pharma'], label: '科研/医疗' },
    { code: 'HW19', name: '含金属羰基化合物废物', examples: '金属羰基化合物生产及使用过程产生的废物', tags: ['factory'], label: '化工制造' },
    { code: 'HW21', name: '含铬废物', examples: '含铬废渣、铬酸洗液及电镀含铬污泥', tags: ['factory', 'lab'], label: '工业/实验' },
    { code: 'HW22', name: '含铜废物', examples: '含铜蚀刻废液、线路板含铜污泥', tags: ['factory'], label: '电子制造' },
    { code: 'HW23', name: '含锌废物', examples: '热镀锌废渣、含锌尘泥及废液', tags: ['factory'], label: '金属加工' },
    { code: 'HW25', name: '含硒废物', examples: '含硒化合物生产与实验废渣', tags: ['lab'], label: '科研院所' },
    { code: 'HW26', name: '含镉废物', examples: '废镍镉电池、含镉颜料及电镀废渣', tags: ['factory'], label: '工业制造' },
    { code: 'HW37', name: '有机磷化合物废物', examples: '含磷阻燃剂、化工合成废液与残渣', tags: ['pharma', 'factory'], label: '化工/医药' },
    { code: 'HW39', name: '含酚废物', examples: '酚醛树脂废渣、含酚废液与废水处理污泥', tags: ['factory', 'lab'], label: '化工/实验' },
    { code: 'HW40', name: '含醚废物', examples: '乙醚等醚类溶剂废液及残渣', tags: ['lab', 'pharma'], label: '实验室/医药' },
    { code: 'HW45', name: '含有机卤化物废物', examples: '二氯甲烷、三氯乙烯等含卤有机废溶剂', tags: ['lab', 'factory'], label: '实验室/化工' },
    { code: 'HW46', name: '含镍废物', examples: '含镍电镀污泥、废镍催化剂', tags: ['factory'], label: '工业制造' },
    { code: 'HW47', name: '含钡废物', examples: '热处理含钡盐浴渣、含钡废渣', tags: ['factory'], label: '金属加工' },
    { code: 'HW48', name: '有色金属采选和冶炼废物', examples: '有色金属冶炼烟灰、炉渣与污泥', tags: ['factory'], label: '工业制造' },
    { code: 'HW50', name: '废催化剂', examples: '化工、汽车尾气净化及环保设施废催化剂', tags: ['4s', 'factory'], label: '4S店/化工' }
  ];

  const hwGrid = document.getElementById('hwGrid');
  if (hwGrid) {
    const filterBtns = document.querySelectorAll('.hw-filter-btn');
    const searchBox = document.getElementById('hwSearchInput');
    const toggleBtn = document.getElementById('hwToggleBtn');
    const selectedBar = document.getElementById('hwSelectedBar');
    const selectedText = document.getElementById('hwSelectedText');
    const applySelectedBtn = document.getElementById('hwApplySelected');

    let activeTag = 'all';
    let keyword = '';
    let expanded = false;
    const selectedCodes = new Set();

    function renderHW() {
      const kw = keyword.trim().toLowerCase();
      const filtered = HW_DATA.filter(function (item) {
        const matchTag = activeTag === 'all' || item.tags.indexOf(activeTag) !== -1;
        const matchKw = !kw ||
          item.code.toLowerCase().indexOf(kw) !== -1 ||
          item.name.toLowerCase().indexOf(kw) !== -1 ||
          item.examples.toLowerCase().indexOf(kw) !== -1;
        return matchTag && matchKw;
      });

      const showAll = expanded || activeTag !== 'all' || kw !== '';
      const visible = showAll ? filtered : filtered.slice(0, 6);

      if (!visible.length) {
        hwGrid.innerHTML = '<div style="grid-column:1/-1;text-align:center;padding:42px;background:#fff;border:1px solid var(--line);color:var(--ink-500);">未匹配到对应危废代码，您可以直接点击右上角「预约收运」由专业环保顾问为您核查名录。</div>';
      } else {
        hwGrid.innerHTML = visible.map(function (item) {
          const isSel = selectedCodes.has(item.code);
          return '<div class="hw-card ' + (isSel ? 'is-selected' : '') + '">' +
            '<div>' +
              '<div class="hw-card-top">' +
                '<span class="hw-code">' + item.code + '</span>' +
                '<span class="hw-tag">' + item.label + '</span>' +
              '</div>' +
              '<h4>' + item.name + '</h4>' +
              '<p>' + item.examples + '</p>' +
            '</div>' +
            '<div class="hw-card-foot">' +
              '<span style="font-size:12px;color:var(--ink-400);">核准收运大类</span>' +
              '<button type="button" class="hw-select-btn" data-hw-code="' + item.code + '">' +
                (isSel ? '<svg class="eco-ico eco-ico-sm"><use href="#ico-check"/></svg> 已加入清单' : '<svg class="eco-ico eco-ico-sm"><use href="#ico-plus"/></svg> 加入咨询单') +
              '</button>' +
            '</div>' +
          '</div>';
        }).join('');
      }

      if (toggleBtn) {
        if (activeTag === 'all' && !kw && filtered.length > 6) {
          toggleBtn.style.display = 'inline-flex';
          toggleBtn.innerHTML = expanded ? '收起名录列表 <svg class="eco-ico eco-ico-sm"><use href="#ico-chevron-up"/></svg>' : '展开全部 29 大类核准危废名录 <svg class="eco-ico eco-ico-sm"><use href="#ico-chevron-down"/></svg>';
        } else {
          toggleBtn.style.display = 'none';
        }
      }

      if (selectedBar && selectedText) {
        if (selectedCodes.size > 0) {
          selectedBar.classList.add('is-visible');
          selectedText.textContent = '已选 ' + selectedCodes.size + ' 类危废：' + Array.from(selectedCodes).join('、');
        } else {
          selectedBar.classList.remove('is-visible');
        }
      }
    }

    hwGrid.addEventListener('click', function (e) {
      const btn = e.target.closest('[data-hw-code]');
      if (!btn) return;
      const code = btn.getAttribute('data-hw-code');
      if (selectedCodes.has(code)) selectedCodes.delete(code);
      else selectedCodes.add(code);
      renderHW();
    });

    filterBtns.forEach(function (btn) {
      btn.addEventListener('click', function () {
        filterBtns.forEach(function (b) { b.classList.remove('is-active'); });
        btn.classList.add('is-active');
        activeTag = btn.getAttribute('data-hw-filter') || 'all';
        renderHW();
      });
    });

    if (searchBox) {
      searchBox.addEventListener('input', function () {
        keyword = searchBox.value;
        renderHW();
      });
    }

    if (toggleBtn) {
      toggleBtn.addEventListener('click', function () {
        expanded = !expanded;
        renderHW();
      });
    }

    if (applySelectedBtn) {
      applySelectedBtn.addEventListener('click', function () {
        const list = Array.from(selectedCodes).join('、');
        openInquiryDrawer('您好，我单位拟咨询以下危废品类的规范化集中收运及报价：' + list + '。预计年产废量约：____吨，请联系沟通。');
      });
    }

    renderHW();
  }

  /* ------------------------------------------------------------------------
     8. Magazine News / Laws / Knowledge Tabs
     ------------------------------------------------------------------------ */
  const tabBtns = document.querySelectorAll('[data-eco-tab]');
  const tabPanels = document.querySelectorAll('[data-eco-panel]');
  if (tabBtns.length) {
    tabBtns.forEach(function (btn) {
      btn.addEventListener('click', function () {
        const key = btn.getAttribute('data-eco-tab');
        tabBtns.forEach(function (b) { b.classList.toggle('is-active', b === btn); });
        tabPanels.forEach(function (p) {
          p.classList.toggle('is-active', p.getAttribute('data-eco-panel') === key);
        });
      });
    });
  }

  /* ------------------------------------------------------------------------
     9. AJAX Guestbook Form Handler (Drawer, Contact Page & Footer Callback)
     ------------------------------------------------------------------------ */
  document.querySelectorAll('.js-guestbook-form').forEach(function (form) {
    form.addEventListener('submit', function (e) {
      e.preventDefault();
      const fb = form.querySelector('.gb-feedback');
      const submitBtn = form.querySelector('button[type="submit"]');
      if (fb) { fb.textContent = '正在提交...'; fb.className = 'gb-feedback'; }
      if (submitBtn) submitBtn.disabled = true;

      const fd = new FormData(form);
      fetch(form.getAttribute('action') || '/api/guestbook', {
        method: 'POST',
        body: fd,
        headers: { 'Accept': 'application/json' }
      })
        .then(function (r) { return r.json(); })
        .then(function (res) {
          if (res && (res.ok || res.success)) {
            if (fb) {
              fb.textContent = res.message || '提交成功！我们的环保服务顾问将尽快与您联系。';
              fb.className = 'gb-feedback is-ok';
            }
            form.reset();
          } else {
            if (fb) {
              fb.textContent = (res && res.error) || '提交失败，请检查必填项或直接致电服务热线。';
              fb.className = 'gb-feedback is-err';
            }
          }
        })
        .catch(function () {
          if (fb) {
            fb.textContent = '网络繁忙，请直接致电 17351768565 联系我们。';
            fb.className = 'gb-feedback is-err';
          }
        })
        .finally(function () {
          if (submitBtn) submitBtn.disabled = false;
        });
    });
  });

  /* ------------------------------------------------------------------------
     10. Image Lightbox
     ------------------------------------------------------------------------ */
  const lightbox = document.getElementById('ecoLightbox');
  const lightboxImg = document.getElementById('ecoLightboxImg');
  if (lightbox && lightboxImg) {
    document.addEventListener('click', function (e) {
      const trigger = e.target.closest('[data-lightbox]');
      if (trigger) {
        e.preventDefault();
        lightboxImg.src = trigger.getAttribute('data-lightbox') || trigger.getAttribute('href');
        lightbox.classList.add('is-open');
      }
    });
    lightbox.addEventListener('click', function () {
      lightbox.classList.remove('is-open');
    });
  }
})();
