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

function updateBilling() {
  const annual = billingToggle?.checked ?? false;
  prices.forEach(price => {
    const amount = annual ? price.dataset.annual : price.dataset.monthly;
    price.innerHTML = `$${amount}<span>/mo</span>`;
  });
}

billingToggle?.addEventListener('change', updateBilling);
updateBilling();


const pageParams = new URLSearchParams(window.location.search);
const configuredWebUrl =
  pageParams.get('web') ||
  pageParams.get('app') ||
  document.body.dataset.tastecodeWebUrl ||
  'http://127.0.0.1:8780/';

function normalizeWebUrl(value) {
  try {
    const url = new URL(value, window.location.href);
    return url.toString();
  } catch (_) {
    return 'http://127.0.0.1:8780/';
  }
}

const tastecodeWebUrl = normalizeWebUrl(configuredWebUrl);
document.querySelectorAll('[data-web-target]').forEach(link => {
  link.href = tastecodeWebUrl;
  link.rel = 'noopener';
});
document.querySelectorAll('[data-web-url-label]').forEach(label => {
  label.textContent = tastecodeWebUrl;
});
