import { setSlice } from "@/lib/reducers/slice";
import type { GitCredential, GitCredentialInput } from "@/lib/types";

/** The deploy key form. On an edit an empty private key or passphrase keeps the stored one. */
export type GitCredentialForm = {
  name: string;
  host: string;
  username: string;
  privateKey: string;
  passphrase: string;
  note: string;
};

/** The key dialog: editingId names the key an edit changes. */
export type GitCredentialDialog = { open: boolean; editingId: number | null };

/** The form that pins a host key. */
export type HostKeyForm = {
  open: boolean;
  host: string;
  port: string;
  /** known_hosts lines, as ssh-keyscan prints them. */
  keys: string;
};

// Requests are react-query mutations: the state here is only what the operator is editing.
export type GitCredentialsPageState = {
  dialog: GitCredentialDialog;
  form: GitCredentialForm;
  hostKey: HostKeyForm;
};

export type GitCredentialsPageAction =
  | { type: "dialogOpened"; credential?: GitCredential }
  | { type: "dialogClosed" }
  | { type: "formChanged"; patch: Partial<GitCredentialForm> }
  | { type: "hostKeyDialogOpened"; host?: string; port?: number; keys?: string }
  | { type: "hostKeyDialogClosed" }
  | { type: "hostKeyChanged"; patch: Partial<Omit<HostKeyForm, "open">> };

const emptyForm: GitCredentialForm = {
  name: "",
  host: "",
  username: "git",
  privateKey: "",
  passphrase: "",
  note: "",
};
const closedDialog: GitCredentialDialog = { open: false, editingId: null };
const emptyHostKey: HostKeyForm = { open: false, host: "", port: "22", keys: "" };

export const initialGitCredentialsPageState: GitCredentialsPageState = {
  dialog: closedDialog,
  form: emptyForm,
  hostKey: emptyHostKey,
};

export function gitCredentialsPageReducer(
  state: GitCredentialsPageState,
  action: GitCredentialsPageAction,
): GitCredentialsPageState {
  switch (action.type) {
    case "dialogOpened": {
      const c = action.credential;
      // An edit starts from the stored key; its private half and passphrase are never sent back.
      const form: GitCredentialForm = c
        ? {
            name: c.name,
            host: c.host,
            username: c.username,
            privateKey: "",
            passphrase: "",
            note: c.note,
          }
        : emptyForm;
      return { ...state, dialog: { open: true, editingId: c ? c.id : null }, form };
    }
    case "dialogClosed":
      return { ...state, dialog: closedDialog, form: emptyForm };
    case "formChanged":
      return setSlice(state, "form", { ...state.form, ...action.patch });
    case "hostKeyDialogOpened":
      return {
        ...state,
        hostKey: { open: true, host: action.host ?? "", port: String(action.port ?? 22), keys: action.keys ?? "" },
      };
    case "hostKeyDialogClosed":
      return setSlice(state, "hostKey", emptyHostKey);
    case "hostKeyChanged":
      return setSlice(state, "hostKey", { ...state.hostKey, ...action.patch });
  }
}

/** gitCredentialPayload is what the form sends: a new key in full, an edit without what was left empty. */
export function gitCredentialPayload(form: GitCredentialForm, editingId: number | null): GitCredentialInput {
  const input: GitCredentialInput = {
    name: form.name.trim(),
    host: form.host.trim().toLowerCase(),
    note: form.note.trim(),
  };
  if (editingId === null) input.username = form.username.trim() || "git";
  else if (form.username.trim()) input.username = form.username.trim();
  if (form.privateKey.trim()) input.private_key = form.privateKey.trim();
  if (editingId === null || form.passphrase !== "") input.passphrase = form.passphrase;
  return input;
}

/** hostKeyPayload is the pinned key the host key form sends. */
export function hostKeyPayload(form: HostKeyForm): { host: string; port: number; keys: string } {
  return { host: form.host.trim().toLowerCase(), port: Number.parseInt(form.port, 10) || 22, keys: form.keys.trim() };
}
