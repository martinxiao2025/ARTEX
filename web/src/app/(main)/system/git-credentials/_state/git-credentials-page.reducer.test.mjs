import {
  gitCredentialPayload,
  gitCredentialsPageReducer,
  hostKeyPayload,
  initialGitCredentialsPageState,
  MAX_PRIVATE_KEY_BYTES,
  privateKeyFromFile,
} from "./git-credentials-page.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

const reduce = (actions, state = initialGitCredentialsPageState) => actions.reduce(gitCredentialsPageReducer, state);

test("the key dialog opens empty for a new key and from the stored key for an edit, without its secrets", () => {
  const added = reduce([{ type: "dialogOpened" }]);
  assert.deepEqual(added.dialog, { open: true, editingId: null });
  assert.deepEqual(added.form, {
    name: "",
    host: "",
    username: "git",
    privateKey: "",
    privateKeyFileName: "",
    passphrase: "",
    note: "",
  });

  const edited = reduce(
    [
      {
        type: "dialogOpened",
        credential: { id: 7, name: "gitlab", host: "gitlab.example.com", username: "deploy", note: "ro" },
      },
    ],
    added,
  );
  assert.deepEqual(edited.dialog, { open: true, editingId: 7 });
  assert.deepEqual(edited.form, {
    name: "gitlab",
    host: "gitlab.example.com",
    username: "deploy",
    privateKey: "",
    privateKeyFileName: "",
    passphrase: "",
    note: "ro",
  });

  const closed = reduce([{ type: "formChanged", patch: { privateKey: "x" } }, { type: "dialogClosed" }], edited);
  assert.deepEqual(closed.dialog, { open: false, editingId: null });
  assert.equal(closed.form.privateKey, "");
  assert.equal(closed.form.privateKeyFileName, "");
});

test("a new key is sent in full; an edit sends only what was filled in", () => {
  const form = {
    name: " GitLab deploy ",
    host: " GitLab.Example.com ",
    username: "",
    privateKey: "  -----BEGIN OPENSSH PRIVATE KEY-----\n  ",
    privateKeyFileName: "id_ed25519",
    passphrase: "",
    note: " read-only ",
  };
  // The file name is a hint for the operator; it never travels with the key.
  assert.deepEqual(gitCredentialPayload(form, null), {
    name: "GitLab deploy",
    host: "gitlab.example.com",
    note: "read-only",
    username: "git",
    private_key: "-----BEGIN OPENSSH PRIVATE KEY-----",
    passphrase: "",
  });
  // A rename resends neither the key nor its passphrase; a new key comes with its own passphrase.
  assert.deepEqual(gitCredentialPayload({ ...form, privateKey: "  " }, 3), {
    name: "GitLab deploy",
    host: "gitlab.example.com",
    note: "read-only",
  });
  assert.deepEqual(gitCredentialPayload({ ...form, username: "ci", passphrase: "s3cret" }, 3), {
    name: "GitLab deploy",
    host: "gitlab.example.com",
    note: "read-only",
    username: "ci",
    private_key: "-----BEGIN OPENSSH PRIVATE KEY-----",
    passphrase: "s3cret",
  });
});

test("a picked key file fills the private key; typing over it forgets where it came from", () => {
  const imported = reduce([
    {
      type: "privateKeyFileImported",
      name: "id_ed25519",
      size: 420,
      text: " \r\n-----BEGIN OPENSSH PRIVATE KEY-----\r\nb3BlbnNzaC1rZXktdjEAAAAA\r\n",
    },
  ]);
  // Trimmed only: the server normalizes the line endings when it parses the key.
  assert.equal(imported.form.privateKey, "-----BEGIN OPENSSH PRIVATE KEY-----\r\nb3BlbnNzaC1rZXktdjEAAAAA");
  assert.equal(imported.form.privateKeyFileName, "id_ed25519");
  assert.equal(imported.importError, "");

  const typed = reduce([{ type: "formChanged", patch: { privateKey: "typed" } }], imported);
  assert.equal(typed.form.privateKey, "typed");
  assert.equal(typed.form.privateKeyFileName, "");
  assert.equal(imported.form.privateKeyFileName, "id_ed25519"); // the earlier state is left alone

  // Another field of the form keeps the file name.
  assert.equal(
    reduce([{ type: "formChanged", patch: { note: "rotated" } }], imported).form.privateKeyFileName,
    "id_ed25519",
  );

  // A refused file leaves the key that is already in the form.
  const refused = reduce(
    [{ type: "privateKeyFileImported", name: "huge", size: MAX_PRIVATE_KEY_BYTES + 1, text: "" }],
    imported,
  );
  assert.equal(refused.importError, "tooLarge");
  assert.equal(refused.form.privateKeyFileName, "id_ed25519");
  assert.equal(refused.form.privateKey, imported.form.privateKey);

  // A taken file clears an earlier refusal, and so does closing the dialog.
  const taken = reduce([{ type: "privateKeyFileImported", name: "deploy.pem", size: 10, text: "KEY" }], refused);
  assert.equal(taken.importError, "");
  assert.equal(taken.form.privateKeyFileName, "deploy.pem");
  assert.equal(reduce([{ type: "dialogClosed" }], refused).importError, "");
});

test("a file that cannot be a key is refused: too large, binary or empty", () => {
  assert.deepEqual(privateKeyFromFile(MAX_PRIVATE_KEY_BYTES, "KEY"), { privateKey: "KEY" });
  assert.deepEqual(privateKeyFromFile(MAX_PRIVATE_KEY_BYTES + 1, "KEY"), { error: "tooLarge" });
  assert.deepEqual(privateKeyFromFile(4, "KEY\0"), { error: "binary" });
  assert.deepEqual(privateKeyFromFile(8, " \r\n\t\n"), { error: "empty" });
  assert.deepEqual(privateKeyFromFile(0, ""), { error: "empty" });
  // A byte-order mark is whitespace to trim(), so it never reaches the server either.
  assert.equal(privateKeyFromFile(4, "\uFEFFKEY").privateKey, "KEY");
});

test("the host key form opens with the pinned key it replaces and sends host, port and lines", () => {
  const opened = reduce([
    { type: "hostKeyDialogOpened", host: "gitlab.example.com", port: 2222, keys: "host ssh-ed25519 AAAA\n" },
    { type: "hostKeyChanged", patch: { keys: "host ssh-ed25519 BBBB\n" } },
  ]);
  assert.deepEqual(opened.hostKey, {
    open: true,
    host: "gitlab.example.com",
    port: "2222",
    keys: "host ssh-ed25519 BBBB\n",
  });
  assert.deepEqual(hostKeyPayload(opened.hostKey), {
    host: "gitlab.example.com",
    port: 2222,
    keys: "host ssh-ed25519 BBBB",
  });
  assert.deepEqual(hostKeyPayload({ open: true, host: "git.example.com", port: "abc", keys: "x" }), {
    host: "git.example.com",
    port: 22,
    keys: "x",
  });
  assert.deepEqual(reduce([{ type: "hostKeyDialogClosed" }], opened).hostKey, {
    open: false,
    host: "",
    port: "22",
    keys: "",
  });
});
