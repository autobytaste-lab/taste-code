const revealEls = document.querySelectorAll('.reveal');
const observer = new IntersectionObserver(
  entries => {
    entries.forEach(entry => {
      if (entry.isIntersecting) {
        entry.target.classList.add('visible');
        observer.unobserve(entry.target);
      }
    });
  },
  { threshold: 0.12 }
);
revealEls.forEach(el => observer.observe(el));

const billingToggle = document.querySelector('#billingToggle');
const prices = document.querySelectorAll('.price');
const simTabs = document.querySelectorAll('[data-sim-tab]');
const simPanes = document.querySelectorAll('[data-sim-pane]');
const simActivity = document.querySelector('[data-sim-activity]');

function updateBilling() {
  const annual = billingToggle?.checked ?? false;
  prices.forEach(price => {
    const amount = annual ? price.dataset.annual : price.dataset.monthly;
    price.innerHTML = `$${amount}<span>/mo</span>`;
  });
}

billingToggle?.addEventListener('change', updateBilling);
updateBilling();

function selectSimulatorPane(name) {
  simTabs.forEach(tab => {
    const selected = tab.dataset.simTab === name;
    tab.classList.toggle('active', selected);
    tab.setAttribute('aria-selected', String(selected));
  });

  simPanes.forEach(pane => {
    pane.classList.toggle('active', pane.dataset.simPane === name);
  });
}

simTabs.forEach(tab => {
  tab.addEventListener('click', () => {
    selectSimulatorPane(tab.dataset.simTab);
  });
});

const activitySteps = [
  '◆ Tools running · 3 tools · Executing $ npm run check',
  '◆ Tools running · 2 tools · read landing/tastecode/styles.css',
  '◆ Tools done · 4 tools · edit index.html, styles.css, app.js',
  '◆ Tools running · 1 tool · verifying responsive layout'
];
let activityIndex = 0;

if (simActivity) {
  window.setInterval(() => {
    activityIndex = (activityIndex + 1) % activitySteps.length;
    simActivity.textContent = activitySteps[activityIndex];
  }, 2600);
}
