// Aplica el tema guardado antes de pintar, para evitar un destello claro en modo oscuro.
try {
  var t = localStorage.getItem("tio-tema");
  document.documentElement.dataset.theme = t === "dark" ? "dark" : "light";
} catch (e) {
  document.documentElement.dataset.theme = "light";
}
