(function () {
  var saved = localStorage.getItem("sikemas_theme");
  var prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  document.documentElement.dataset.theme = saved === "dark" || saved === "light" ? saved : (prefersDark ? "dark" : "light");
})();
