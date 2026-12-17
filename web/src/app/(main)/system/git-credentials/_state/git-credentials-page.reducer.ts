import { setSlice } from "@/lib/reducers/slice";
import type { GitCredential, GitCredentialInput } from "@/lib/types";

/**
 * The largest private key the server accepts (codesource.MaxPrivateKeySize). A bigger file is
 * refused before it is read.
 */
export const MAX_PRIVATE_KEY_BYTES = 16 * 1024;

/** Why a picked file cannot be imported as a private key. */
export type PrivateKeyImportError = "tooLarge" | "empty" | "binary";

export type PrivateKeyImport =
  | { privateKey: string; error?: undefined }
  | { privateKey?: undefined; error: PrivateKeyImportError };

/** The deploy key form. On an edit an empty private key or passphrase keeps the stored one. */
export type GitCredentialForm = {
  name: string;
  host: string;
  username: string;
  privateKey: string;
  /** The file the private key was imported from; empty when it was typed or edited since. */
  privateKeyFileName: string;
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
  /** Why the last imported file was refused; "" when it was taken or none was picked. */
  importError: PrivateKeyImportError | "";
};

export type GitCredentialsPageAction =
  | { type: "dialogOpened"; credential?: GitCredential }
  | { type: "dialogClosed" }
  | { type: "formChanged"; patch: Partial<GitCredentialForm> }
  /** A private key file picked in the dialog: its text replaces the key in the form. */
  | { type: "privateKeyFileImported"; name: string; size: number; text: string }
  | { type: "hostKeyDialogOpened"; host?: string; port?: number; keys?: string }
  | { type: "hostKeyDialogClosed" }
  | { type: "hostKeyChanged"; patch: Partial<Omit<HostKeyForm, "open">> };

const emptyForm: GitCredentialForm = {
  name: "",
  host: "",
  username: "git",
  privateKey: "",
  privateKeyFileName: "",
  passphrase: "",
  note: "",
};
const closedDialog: GitCredentialDialog = { open: false, editingId: null };
const emptyHostKey: HostKeyForm = { open: false, host: "", port: "22", keys: "" };

export const initialGitCredentialsPageState: GitCredentialsPageState = {
  dialog: closedDialog,
  form: emptyForm,
  hostKey: emptyHostKey,
  importError: "",
};

/**
 * privateKeyFromFile is what a picked key file contributes to the form: its trimmed text, or
 * nothing when the file cannot be a key. Line endings and a byte-order mark are normalized by
 * the server, which parses the key.
 */
export function privateKeyFromFile(size: number, text: string): PrivateKeyImport {
  if (size > MAX_PRIVATE_KEY_BYTES) return { error: "tooLarge" };
  // A file with a NUL is not text: a PuTTY .ppk or another binary format, never a key in
  // OpenSSH or PEM form.
  if (text.includes("\0")) return { error: "binary" };
  const privateKey = text.trim();
  if (privateKey === "") return { error: "empty" };
  return { privateKey };
}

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
            privateKeyFileName: "",
            passphrase: "",
            note: c.note,
          }
        : emptyForm;
      return { ...state, dialog: { open: true, editingId: c ? c.id : null }, form, importError: "" };
    }
    case "dialogClosed":
      return { ...state, dialog: closedDialog, form: emptyForm, importError: "" };
    case "formChanged": {
      // Once the key is typed over, the file it came from no longer describes it.
      const form =
        action.patch.privateKey === undefined
          ? { ...state.form, ...action.patch }
          : { ...state.form, ...action.patch, privateKeyFileName: "" };
      return setSlice(state, "form", form);
    }
    case "privateKeyFileImported": {
      const imported = privateKeyFromFile(action.size, action.text);
      if (imported.error) return { ...state, importError: imported.error };
      return {
        ...state,
        importError: "",
        form: { ...state.form, privateKey: imported.privateKey, privateKeyFileName: action.name },
      };
    }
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
