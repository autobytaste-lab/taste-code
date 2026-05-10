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
