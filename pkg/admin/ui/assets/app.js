// Auto-refresh the admin panel every 30 seconds.
// Also adds a subtle fade-in animation on load.
(function () {
  document.body.style.opacity = '0';
  document.body.style.transition = 'opacity .3s ease';
  window.addEventListener('DOMContentLoaded', function () {
    document.body.style.opacity = '1';
  });

  // Highlight the current page's route in the table.
  var rows = document.querySelectorAll('.routes-table tbody tr');
  rows.forEach(function (row) {
    var pattern = row.querySelector('.pattern');
    if (pattern && window.location.pathname === pattern.textContent.trim()) {
      row.style.background = 'rgba(0,217,163,.06)';
    }
  });
})();
