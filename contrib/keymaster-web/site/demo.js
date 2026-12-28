async function launch() {
  const status = document.querySelector("#status");
  const go = new Go();
  try {
    const response = await fetch("main.wasm");
    if (!response.ok) throw new Error(`WebAssembly load returned ${response.status}`);
    const compiled = await WebAssembly.instantiateStreaming(response, go.importObject);
    status.hidden = true;
    await go.run(compiled.instance);
    const startupError = document.body.dataset.startupError;
    if (startupError) throw new Error(startupError);
  } catch (error) {
    status.textContent = error.message;
    status.hidden = false;
  }
}
launch();

const passwordDialog = document.querySelector("#operator-password");
const passwordForm = document.querySelector("#operator-password-form");
const passwordStatus = document.querySelector("#operator-password-status");
const passwordClose = document.querySelector("#operator-password-close");
const passwordSave = document.querySelector("#operator-password-save");
// Keep native edits inside the dialogs and out of the canvas keyboard handler.
function isolateNativeInput(dialog) {
  for (const eventName of [
    "keydown", "keyup", "beforeinput", "input",
    "compositionstart", "compositionupdate", "compositionend", "paste",
  ]) {
    dialog.addEventListener(eventName, event => event.stopPropagation());
  }
}
isolateNativeInput(passwordDialog);
isolateNativeInput(document.querySelector("#operator-passkeys"));

let passwordSaving = false;
let passwordChanged = false;

passwordClose.addEventListener("click", () => passwordDialog.close());
passwordDialog.addEventListener("cancel", event => {
  if (passwordSaving) event.preventDefault();
});
passwordDialog.addEventListener("close", () => {
  passwordForm.reset();
  passwordStatus.textContent = "";
  passwordClose.textContent = "Cancel";
  passwordSave.hidden = false;
  for (const input of passwordForm.querySelectorAll("input[type=password]")) {
    input.disabled = false;
  }
  passwordChanged = false;
});

passwordForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (passwordSaving || passwordChanged) return;
  const current = passwordForm.elements.current.value;
  const next = passwordForm.elements.next.value;
  if (next !== passwordForm.elements.confirmation.value) {
    passwordStatus.textContent = "The new passwords do not match.";
    passwordForm.elements.confirmation.focus();
    return;
  }
  if (Array.from(next).length < 6) {
    passwordStatus.textContent = "Use at least six characters.";
    passwordForm.elements.next.focus();
    return;
  }
  passwordForm.reset();
  passwordSaving = true;
  passwordSave.disabled = passwordClose.disabled = true;
  passwordStatus.textContent = "Changing the operator password…";
  try {
    const response = await fetch("/api/v1/operator/password", {
      method: "POST",
      credentials: "same-origin",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({current, next}),
    });
    if (response.status !== 204) {
      passwordStatus.textContent = (await response.text()).trim() || "Could not change the password.";
      passwordForm.elements.current.focus();
      return;
    }
    passwordChanged = true;
    resetSessionActivity();
    for (const input of passwordForm.querySelectorAll("input[type=password]")) {
      input.disabled = true;
    }
    passwordSave.hidden = true;
    passwordClose.textContent = "Done";
    passwordStatus.textContent = "Password changed. You’re still signed in here.";
  } catch {
    passwordStatus.textContent = "The server could not be reached. Check which password works before trying again.";
  } finally {
    passwordSaving = false;
    passwordSave.disabled = passwordClose.disabled = false;
    if (passwordChanged) passwordClose.focus();
  }
});

const timeoutDialog = document.querySelector("#operator-session-timeout");
const timeoutForm = document.querySelector("#operator-timeout-form");
const timeoutInput = document.querySelector("#operator-timeout-minutes");
const timeoutStatus = document.querySelector("#operator-timeout-status");
const timeoutSave = document.querySelector("#operator-timeout-save");
const timeoutClose = document.querySelector("#operator-timeout-close");
const timeoutURL = "/api/v1/settings/session-timeout";
let timeoutSaving = false;
let timeoutLoad = null;
isolateNativeInput(timeoutDialog);

window.openKeymasterSessionTimeout = async function () {
  if (timeoutDialog.open) return;
  const request = new AbortController();
  timeoutLoad = request;
  timeoutInput.value = "";
  timeoutInput.disabled = timeoutSave.disabled = true;
  timeoutStatus.textContent = "Loading session timeout…";
  timeoutDialog.showModal();
  try {
    const response = await fetch(timeoutURL, {signal: request.signal, credentials: "same-origin"});
    if (!response.ok) throw new Error((await response.text()).trim());
    const setting = await response.json();
    if (request.signal.aborted) return;
    timeoutInput.value = setting.minutes;
    timeoutInput.disabled = timeoutSave.disabled = false;
    timeoutStatus.textContent = "";
    timeoutInput.focus();
  } catch (error) {
    if (!request.signal.aborted) {
      timeoutStatus.textContent = error.message || "Could not load the session timeout.";
    }
  }
};

timeoutClose.addEventListener("click", () => timeoutDialog.close());
timeoutDialog.addEventListener("cancel", event => {
  if (timeoutSaving) event.preventDefault();
});
timeoutDialog.addEventListener("close", () => {
  timeoutLoad?.abort();
  timeoutStatus.textContent = "";
  timeoutClose.textContent = "Cancel";
});

timeoutForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (timeoutSaving || timeoutInput.disabled) return;
  const minutes = timeoutInput.valueAsNumber;
  timeoutSaving = true;
  timeoutSave.disabled = timeoutClose.disabled = true;
  timeoutStatus.textContent = "Saving…";
  try {
    const response = await fetch(timeoutURL, {
      method: "POST",
      credentials: "same-origin",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({minutes}),
    });
    if (response.status !== 204) throw new Error((await response.text()).trim());
    timeoutStatus.textContent = "Saved. The new limit applies the next time you sign in.";
    timeoutClose.textContent = "Done";
  } catch (error) {
    timeoutStatus.textContent = error.message || "Could not save the session timeout.";
  } finally {
    timeoutSaving = false;
    timeoutSave.disabled = timeoutClose.disabled = false;
  }
});

// Renew the idle deadline only on real interactions with this visible tab.
// Coalesce a burst of input into at most one request per interval, including
// its final input. There is no repeating timer for an idle tab.
const activityInterval = 15000;
const expiredSession = document.querySelector("#operator-session-expired");
let lastActivityRequest = -Infinity;
let pendingActivity = null;
let activityTimer = null;
let sessionExpired = false;
let activityGeneration = 0;

function resetSessionActivity() {
  activityGeneration++;
  clearTimeout(activityTimer);
  activityTimer = pendingActivity = null;
  lastActivityRequest = -Infinity;
  sessionExpired = false;
  expiredSession.hidden = true;
}

function renewSessionFromInput() {
  activityTimer = null;
  if (sessionExpired || pendingActivity === null) return;
  const now = performance.now();
  const delay = lastActivityRequest + activityInterval - now;
  if (delay > 0) {
    activityTimer = setTimeout(renewSessionFromInput, delay);
    return;
  }
  if (now - pendingActivity > activityInterval) {
    pendingActivity = null;
    return;
  }
  pendingActivity = null;
  lastActivityRequest = now;
  const generation = activityGeneration;
  fetch("/api/v1/session/activity", {
    method: "POST",
    credentials: "same-origin",
    headers: {"Content-Type": "application/json"},
    body: "{}",
  }).then(response => {
    if (response.status === 401 && generation === activityGeneration && !passwordSaving) {
      sessionExpired = true;
      expiredSession.hidden = false;
      clearTimeout(activityTimer);
    }
  }).catch(() => {
    // A temporary network failure can be retried on the next interaction.
  });
}

function noteKeymasterInput(event) {
  if (!event.isTrusted || document.visibilityState !== "visible" || sessionExpired) return;
  pendingActivity = performance.now();
  if (activityTimer === null) renewSessionFromInput();
}

for (const type of ["pointerdown", "keydown", "wheel", "input"]) {
  window.addEventListener(type, noteKeymasterInput, {capture: true, passive: true});
}
