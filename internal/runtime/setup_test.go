package runtime

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const setupHash = "bcrypt:14:$2a$14$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
const setupPassword = "synthetic-browser-password"
const setupAdmin = "synthetic-native-admin-key"

func managedFixture(t *testing.T) (string, Config) {
	t.Helper()
	state := filepath.Join(t.TempDir(), "state")
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	c := testConfig(t)
	if err = session.Commit(c, setupAdmin, setupPassword, setupHash); err != nil {
		t.Fatal(err)
	}
	saved, err := Load(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, saved
}

func TestManagedSetupStoresOnlyBrowserHashAndProtectsPermissions(t *testing.T) {
	state, c := managedFixture(t)
	if c.PasswordFile != "" || c.PasswordHash != setupHash {
		t.Fatal("managed browser credential is not hash-only")
	}
	if filepath.Dir(c.AdminKeyFile) != filepath.Join(state, "credentials") {
		t.Fatal("admin key did not move into state")
	}
	admin, err := ReadSecret(c.AdminKeyFile)
	if err != nil || admin != setupAdmin {
		t.Fatal("managed admin key unreadable", err)
	}
	for _, path := range []string{state, filepath.Join(state, "credentials")} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("private directory permissions", path, err)
		}
	}
	err = filepath.WalkDir(state, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(setupPassword)) {
			t.Fatal("plaintext browser password persisted")
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm() != 0600 {
			t.Fatal("private file permissions", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestManagedSetupRerunKeepsIdentityAndPreservesFederation(t *testing.T) {
	state, c := managedFixture(t)
	c.Federation = &Federation{Driver: "generic", Issuer: "https://issuer.example.test", ClientID: "test-client", ClientSecretFile: "/private/oidc", AllowedSubjects: []string{"immutable-subject"}}
	data, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(state, "config.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"users.json", "ca-fixture"} {
		if err := os.WriteFile(filepath.Join(state, name), []byte("untouched identity fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	signing, _ := os.ReadFile(filepath.Join(state, "signing-key"))
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	current, found := session.Existing()
	if !found {
		t.Fatal("existing state not found")
	}
	current.Origin = "https://updated.example.test:9443"
	current.Federation = nil
	if err = session.Commit(current, "", "", ""); err != nil {
		t.Fatal(err)
	}
	saved, err := Load(state)
	if err != nil || saved.Origin != current.Origin || saved.PasswordHash != c.PasswordHash || saved.AdminKeyFile != c.AdminKeyFile || saved.Federation == nil || saved.Federation.AllowedSubjects[0] != "immutable-subject" {
		t.Fatal("rerun replaced preserved configuration", err)
	}
	after, _ := os.ReadFile(filepath.Join(state, "signing-key"))
	if !bytes.Equal(signing, after) {
		t.Fatal("signing identity changed")
	}
	for _, name := range []string{"users.json", "ca-fixture"} {
		data, err := os.ReadFile(filepath.Join(state, name))
		if err != nil || string(data) != "untouched identity fixture" {
			t.Fatal("identity file changed", name, err)
		}
	}
}

func TestManagedSetupMigratesLegacyAdminAndBrowserCredential(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	c := testConfig(t)
	if err := Init(state, c); err != nil {
		t.Fatal(err)
	}
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	current, _ := session.Existing()
	if err = session.Commit(current, "", setupPassword, setupHash); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(c.AdminKeyFile); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(c.PasswordFile); err != nil {
		t.Fatal(err)
	}
	saved, err := Load(state)
	if err != nil {
		t.Fatal(err)
	}
	if saved.PasswordFile != "" || saved.PasswordHash != setupHash {
		t.Fatal("legacy password file still needed")
	}
	if _, err = ReadSecret(saved.AdminKeyFile); err != nil {
		t.Fatal("external admin mount still needed", err)
	}
}

func TestSetupValidationAndAbortLeaveExistingConfigurationUnchanged(t *testing.T) {
	state, c := managedFixture(t)
	before, _ := os.ReadFile(filepath.Join(state, "config.json"))
	signing, _ := os.ReadFile(filepath.Join(state, "signing-key"))
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = BeginSetup(state); err == nil {
		t.Fatal("concurrent setup acquired runtime state")
	}
	if err = Init(state, testConfig(t)); err == nil {
		t.Fatal("legacy init bypassed setup lock")
	}
	for _, tc := range []struct{ admin, password, hash string }{
		{"short", setupPassword, setupHash},
		{"synthetic native admin", setupPassword, setupHash},
		{setupAdmin, "short", setupHash},
		{setupAdmin, setupPassword, "bcrypt:14:$2a$14$bad"},
		{setupAdmin, "", setupHash},
	} {
		if err = session.Commit(c, tc.admin, tc.password, tc.hash); err == nil {
			t.Fatal("invalid setup credential committed")
		}
	}
	invalid := c
	invalid.Origin = "http://unsafe.example.test"
	if err = session.Commit(invalid, setupAdmin, setupPassword, setupHash); err == nil {
		t.Fatal("invalid config committed")
	}
	if err = session.Close(); err != nil {
		t.Fatal(err)
	}
	if err = session.Commit(c, setupAdmin, setupPassword, setupHash); err == nil {
		t.Fatal("closed setup session committed")
	}
	after, _ := os.ReadFile(filepath.Join(state, "config.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("failed setup changed configuration")
	}
	after, _ = os.ReadFile(filepath.Join(state, "signing-key"))
	if !bytes.Equal(signing, after) {
		t.Fatal("failed setup changed signing key")
	}
	files, err := os.ReadDir(filepath.Join(state, "credentials"))
	if err != nil || len(files) != 1 {
		t.Fatal("failed setup left staged secret files", err)
	}
}

func TestFreshSetupRecoversPartialInitialisationWithoutReplacingSigningKey(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	key := []byte(strings.Repeat("a", 64))
	if err := os.WriteFile(filepath.Join(state, "signing-key"), key, 0600); err != nil {
		t.Fatal(err)
	}
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err = session.Commit(testConfig(t), setupAdmin, setupPassword, setupHash); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(state, "signing-key"))
	if !bytes.Equal(key, after) {
		t.Fatal("partial identity key replaced")
	}
}

func TestFreshSetupFailureCleansNewFiles(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	// A filesystem error after staging must not leave half a configuration/key pair.
	if err = os.Mkdir(filepath.Join(state, "config.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = session.Commit(testConfig(t), setupAdmin, setupPassword, setupHash); err == nil {
		t.Fatal("configuration rename over directory succeeded")
	}
	if _, err = os.Stat(filepath.Join(state, "signing-key")); !os.IsNotExist(err) {
		t.Fatal("failed fresh setup left signing key", err)
	}
	files, err := os.ReadDir(filepath.Join(state, "credentials"))
	if err != nil || len(files) != 0 {
		t.Fatal("failed setup left admin key", err)
	}
}

func TestConfiguredBrowserUserOnlyOverwritesChangedPassword(t *testing.T) {
	state, c := managedFixture(t)
	generated, err := Caddyfile(state, c, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(generated, "roles authp/admin") || !strings.Contains(generated, setupHash) || strings.Contains(generated, setupPassword) {
		t.Fatal("managed static user configuration missing or plaintext exposed")
	}
	if strings.Contains(generated, " overwrite") {
		t.Fatal("new user requested unnecessary password overwrite")
	}
	rawHash := strings.SplitN(setupHash, ":", 3)[2]
	for _, tc := range []struct {
		hash          string
		disabled      bool
		wantOverwrite bool
	}{{rawHash, false, false}, {rawHash, true, true}, {"different-hash", false, true}} {
		data, _ := json.Marshal(map[string]any{"users": []any{map[string]any{"username": c.Username, "email_address": map[string]any{"address": "preserved@example.test"}, "passwords": []any{map[string]any{"hash": tc.hash, "disabled": tc.disabled}}}}})
		if err = os.WriteFile(filepath.Join(state, "users.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		generated, err = Caddyfile(state, c, strings.Repeat("a", 64))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(generated, " overwrite") != tc.wantOverwrite || !strings.Contains(generated, "preserved@example.test") {
			t.Fatal("incorrect static password update decision")
		}
		after, _ := os.ReadFile(filepath.Join(state, "users.json"))
		if !bytes.Equal(data, after) {
			t.Fatal("configuration generation mutated user database")
		}
	}
}

func TestBeginSetupRejectsSymlinkedStateFilesWithoutChangingTargets(t *testing.T) {
	for _, name := range []string{".run.lock", "config.json"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			state := filepath.Join(root, "state")
			target := filepath.Join(root, "unrelated")
			if err := os.Mkdir(state, 0755); err != nil {
				t.Fatal(err)
			}
			original := []byte("unrelated file must remain unchanged")
			if err := os.WriteFile(target, original, 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(target, 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(state, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(state, name)); err != nil {
				t.Fatal(err)
			}
			if session, err := BeginSetup(state); err == nil {
				session.Close()
				t.Fatal("symlinked state file accepted")
			}
			data, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(data, original) {
				t.Fatal("symlink target changed", err)
			}
			info, err := os.Stat(target)
			if err != nil || info.Mode().Perm() != 0644 {
				t.Fatal("symlink target permissions changed", err)
			}
			info, err = os.Stat(state)
			if err != nil || info.Mode().Perm() != 0755 {
				t.Fatal("state permissions changed before confirmation", err)
			}
		})
	}
}

func TestSetupDoesNotTouchSymlinkedCredentialsDirectory(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	target := filepath.Join(root, "outside")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0755); err != nil {
		t.Fatal(err)
	}
	session, err := BeginSetup(state)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err = os.Symlink(target, filepath.Join(state, "credentials")); err != nil {
		t.Fatal(err)
	}
	if err = session.Commit(testConfig(t), setupAdmin, setupPassword, setupHash); err == nil {
		t.Fatal("symlinked credentials directory accepted")
	}
	files, err := os.ReadDir(target)
	if err != nil || len(files) != 0 {
		t.Fatal("credential files written outside state", err)
	}
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatal("outside directory permissions changed", err)
	}
}

func TestStaticBrowserUserRejectsDatabaseEmailPlaceholders(t *testing.T) {
	state, c := managedFixture(t)
	data, _ := json.Marshal(map[string]any{"users": []any{map[string]any{"username": c.Username, "email_address": map[string]any{"address": "{env.UNRELATED_SECRET}@example.test"}}}})
	if err := os.WriteFile(filepath.Join(state, "users.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Caddyfile(state, c, strings.Repeat("a", 64)); err == nil {
		t.Fatal("user database email became a Caddy placeholder")
	}
}
