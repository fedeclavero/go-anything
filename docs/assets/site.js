const note = document.querySelector("[data-language-note]");
const languageLink = document.querySelector("[data-language]");
const siteLanguage = document.documentElement.lang;
const preferenceKey = "go-anything-site-language";

function storedLanguage() {
  try {
    return sessionStorage.getItem(preferenceKey);
  } catch {
    return null;
  }
}

function remember(language) {
  try {
    sessionStorage.setItem(preferenceKey, language);
  } catch {
    // Links and the current page still work if storage is disabled.
  }
}

const preferredLanguage = storedLanguage() ?? navigator.language?.split("-")[0]?.toLowerCase();
if (note && languageLink?.dataset.language === preferredLanguage) {
  note.hidden = false;
}

languageLink?.addEventListener("click", () => remember(languageLink.dataset.language));
note?.querySelector("a")?.addEventListener("click", () => remember(languageLink.dataset.language));
note?.querySelector("button")?.addEventListener("click", () => {
  remember(siteLanguage);
  note.hidden = true;
  languageLink?.focus();
});

const copyLabels = siteLanguage === "es"
  ? { copy: "Copiar comandos", success: "Comandos copiados", failure: "Seleccioná el texto para copiarlo" }
  : { copy: "Copy commands", success: "Commands copied", failure: "Select the text to copy it" };

if (navigator.clipboard?.writeText) {
  for (const code of document.querySelectorAll("main pre > code")) {
    const actions = document.createElement("div");
    actions.className = "code-actions";
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = copyLabels.copy;
    button.setAttribute("aria-label", `${copyLabels.copy} · ${code.parentElement.getAttribute("aria-label")}`);
    const status = document.createElement("span");
    status.setAttribute("role", "status");
    button.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(code.textContent);
        status.textContent = copyLabels.success;
      } catch {
        status.textContent = copyLabels.failure;
      }
    });
    actions.append(button, status);
    code.parentElement.after(actions);
  }
}
