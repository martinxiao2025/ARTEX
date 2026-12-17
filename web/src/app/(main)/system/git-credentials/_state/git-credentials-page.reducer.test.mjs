import {
  gitCredentialPayload,
  gitCredentialsPageReducer,
  hostKeyPayload,
  initialGitCredentialsPageState,
} from "./git-credentials-page.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

const reduce = (actions, state = initialGitCredentialsPageState) => actions.reduce(gitCredentialsPageReducer, state);

test("the key dialog opens empty for a new key and from the stored key for an edit, without its secrets", () => {
  const added = reduce([{ type: "dialogOpened" }]);
  assert.deepEqual(added.dialog, { open: true, editingId: null });
  assert.deepEqual(added.form, { name: "", host: "", username: "git", privateKey: "", passphrase: "", note: "" });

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
    passphrase: "",
    note: "ro",
  });

  const closed = reduce([{ type: "formChanged", patch: { privateKey: "x" } }, { type: "dialogClosed" }], edited);
  assert.deepEqual(closed.dialog, { open: false, editingId: null });
  assert.equal(closed.form.privateKey, "");
});

test("a new key is sent in full; an edit sends only what was filled in", () => {
  const form = {
    name: " GitLab deploy ",
    host: " GitLab.Example.com ",
    username: "",
    privateKey: "  -----BEGIN OPENSSH PRIVATE KEY-----\n  ",
    passphrase: "",
    note: " read-only ",
  };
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
