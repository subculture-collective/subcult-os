// Sets the theme before the page is drawn. A file, because the pages allow no inline scripts.
try {
  const appearance = localStorage.getItem('subcult.appearance');
  document.documentElement.dataset.theme = appearance === 'light' || appearance === 'dark' ? appearance : 'system';
} catch {
  document.documentElement.dataset.theme = 'system';
}
