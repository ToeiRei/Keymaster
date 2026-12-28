"use strict";

(() => {
  const credentialType = window.PublicKeyCredential;
  const supported = window.isSecureContext &&
    typeof credentialType?.parseCreationOptionsFromJSON === "function" &&
    typeof credentialType?.parseRequestOptionsFromJSON === "function" &&
    typeof credentialType?.prototype.toJSON === "function";

  async function request(path, input) {
    const options = input === undefined ? {} : {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify(input),
    };
    const response = await fetch(path, options);
    if (!response.ok) throw new Error((await response.text()).trim());
    if (response.status !== 204) return response.json();
  }

  function passkeyError(error) {
    if (error.name === "NotAllowedError") return "The passkey prompt was canceled, timed out, or found no matching passkey.";
    if (error.name === "InvalidStateError") return "This authenticator already has a Keymaster passkey.";
    if (error instanceof TypeError) return "Could not reach Keymaster or use this browser’s passkey support.";
    return error.message || "The passkey operation failed.";
  }

  const signIn = document.querySelector("#passkey-signin");
  if (signIn && supported) {
    const status = document.querySelector("#passkey-signin-status");
    signIn.hidden = false;
    signIn.addEventListener("click", async () => {
      signIn.disabled = true;
      status.textContent = "Waiting for your passkey…";
      try {
        const {publicKey} = await request("/api/v1/passkey-login/begin", {});
        const credential = await navigator.credentials.get({
          publicKey: credentialType.parseRequestOptionsFromJSON(publicKey),
        });
        await request("/api/v1/passkey-login/finish", credential.toJSON());
        location.replace("/");
      } catch (error) {
        status.textContent = passkeyError(error);
        signIn.disabled = false;
      }
    });
  }

  const dialog = document.querySelector("#operator-passkeys");
  if (!dialog) return;
  const form = dialog.querySelector("form");
  const list = dialog.querySelector("ul");
  const status = dialog.querySelector("[role=status]");
  const close = dialog.querySelector("#operator-passkeys-close");
  const add = form.querySelector("button[type=submit]");
  const empty = dialog.querySelector("#operator-passkeys-empty");
  let busy = false;

  async function update(operation) {
    if (busy) return;
    busy = true;
    close.disabled = add.disabled = true;
    for (const button of list.querySelectorAll("button")) button.disabled = true;
    try {
      await operation();
    } catch (error) {
      status.textContent = passkeyError(error);
    } finally {
      busy = false;
      close.disabled = false;
      add.disabled = !supported;
      for (const button of list.querySelectorAll("button")) button.disabled = false;
    }
  }

  async function refresh() {
    const keys = await request("/api/v1/passkeys");
    list.replaceChildren();
    empty.hidden = keys.length !== 0;
    for (const key of keys) {
      const row = document.createElement("li");
      const name = document.createElement("span");
      name.textContent = `${key.name} · added ${new Date(key.created).toLocaleDateString()}`;
      const remove = document.createElement("button");
      remove.type = "button";
      remove.textContent = "Remove";
      remove.disabled = busy;
      remove.setAttribute("aria-label", `Remove passkey ${key.name}`);
      remove.addEventListener("click", () => {
        if (busy || !window.confirm(`Remove “${key.name}” from Keymaster sign-in?`)) return;
        void update(async () => {
          status.textContent = "Removing passkey…";
          await request("/api/v1/passkeys/remove", {id: key.id});
          row.remove();
          empty.hidden = list.childElementCount !== 0;
          status.textContent = "Passkey removed from Keymaster. You can also delete it from your device or password manager.";
          (list.querySelector("button") || close).focus();
        });
      });
      row.append(name, remove);
      list.append(row);
    }
  }

  close.addEventListener("click", () => dialog.close());
  dialog.addEventListener("cancel", event => {
    if (busy) event.preventDefault();
  });
  dialog.addEventListener("close", () => form.reset());
  form.addEventListener("submit", event => {
    event.preventDefault();
    if (!supported || busy) return;
    void update(async () => {
      const name = form.elements.name.value;
      const password = form.elements.password.value;
      form.elements.password.value = "";
      status.textContent = "Waiting for your authenticator…";
      const {publicKey} = await request("/api/v1/passkeys/register/begin", {name, password});
      const credential = await navigator.credentials.create({
        publicKey: credentialType.parseCreationOptionsFromJSON(publicKey),
      });
      await request("/api/v1/passkeys/register/finish", credential.toJSON());
      form.reset();
      status.textContent = "Passkey added.";
      await refresh();
    });
  });

  window.openKeymasterPasskeys = () => {
    if (dialog.open) return;
    empty.hidden = true;
    list.replaceChildren();
    dialog.showModal();
    void update(async () => {
      status.textContent = "Loading passkeys…";
      await refresh();
      status.textContent = supported ? "" : "This browser can remove existing passkeys. Use a current browser over HTTPS to add one.";
    });
  };
})();
