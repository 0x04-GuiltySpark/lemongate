package runtime

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"
)

var importedBrowserHash = regexp.MustCompile(`^bcrypt:14:\$2[aby]\$14\$[./A-Za-z0-9]{53}$`)

// ValidateAdminSecret checks the same whitespace boundary as the HTTP adapter.
func ValidateAdminSecret(value string) error {
	if len(value) < 16 || strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return errors.New("LEMONADE_ADMIN_API_KEY must contain at least 16 characters without whitespace or control characters")
	}
	return nil
}

// ValidateBrowserPassword accepts one terminal line bounded by bcrypt's input limit.
func ValidateBrowserPassword(value string) error {
	if len(value) < 16 || len(value) > 72 || strings.TrimSpace(value) == "" || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return errors.New("browser password must contain 16 to 72 bytes on one line without control characters")
	}
	return nil
}

// SetupSession owns the stopped-runtime lock from inspection until commit/close.
// New secret files are immutable; replacing config.json is the transaction commit.
type SetupSession struct {
	state     string
	lock      *os.File
	existing  Config
	found     bool
	committed bool
}

// BeginSetup opens a private state directory and refuses active or concurrent setup.
func BeginSetup(state string) (*SetupSession, error) {
	abs, err := filepath.Abs(state)
	if err != nil {
		return nil, err
	}
	if err = ensureStateDirectory(abs); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(abs, ".run.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := lock.Stat()
	if err != nil || !info.Mode().IsRegular() {
		lock.Close()
		return nil, errors.New("state lock must be a regular file")
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("stop LemonGate before running setup; another runtime or setup owns this state")
	}
	session := &SetupSession{state: abs, lock: lock}
	c, err := readSetupConfig(abs)
	if err == nil {
		session.existing, session.found = c, true
		return session, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		session.Close()
		return nil, fmt.Errorf("read existing configuration: %w", err)
	}
	// Only a missing config is a new setup; missing referenced files are dealt with by prompts.
	if _, e := os.Stat(filepath.Join(abs, "config.json")); !errors.Is(e, fs.ErrNotExist) {
		session.Close()
		return nil, errors.New("cannot read existing configuration")
	}
	return session, nil
}

// Existing returns an independent copy so prompt edits cannot change the snapshot.
func (s *SetupSession) Existing() (Config, bool) {
	c := s.existing
	c.Aliases = append([]string(nil), c.Aliases...)
	if c.Federation != nil {
		copy := *c.Federation
		copy.AllowedEmails = append([]string(nil), copy.AllowedEmails...)
		copy.AllowedSubjects = append([]string(nil), copy.AllowedSubjects...)
		c.Federation = &copy
	}
	return c, s.found
}

// Close releases the state lock. An interrupted prompt has not changed configuration.
func (s *SetupSession) Close() error {
	if s.lock == nil {
		return nil
	}
	lock := s.lock
	s.lock = nil
	unlockErr := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	closeErr := lock.Close()
	return errors.Join(unlockErr, closeErr)
}

// Commit stores a managed admin key and password hash, preserving identity and PKI.
// Empty inputs retain existing values; plaintext browser passwords are never stored.
func (s *SetupSession) Commit(c Config, admin, password, passwordHash string) error {
	if s.lock == nil || s.committed {
		return errors.New("setup session is closed or already committed")
	}
	if s.found {
		if c.Username != s.existing.Username {
			return errors.New("setup cannot replace the existing browser username")
		}
		// Interactive setup does not own federation configuration.
		c.Federation = s.existing.Federation
	}
	if admin == "" {
		if !s.found {
			return errors.New("enter the existing native LEMONADE_ADMIN_API_KEY")
		}
		var err error
		admin, err = ReadSecret(s.existing.AdminKeyFile)
		if err != nil {
			return errors.New("existing admin key is unavailable; enter its native LEMONADE_ADMIN_API_KEY value")
		}
	}
	if err := ValidateAdminSecret(admin); err != nil {
		return err
	}
	if password != "" {
		if err := ValidateBrowserPassword(password); err != nil {
			return err
		}
		if !importedBrowserHash.MatchString(passwordHash) {
			return errors.New("browser password hashing did not return a supported bcrypt hash")
		}
		c.PasswordHash = passwordHash
		c.PasswordFile = ""
	} else {
		if passwordHash != "" {
			return errors.New("a new password hash requires a browser password")
		}
		if !s.found {
			return errors.New("choose a browser password for the initial setup")
		}
		c.PasswordHash = s.existing.PasswordHash
		c.PasswordFile = s.existing.PasswordFile
		if c.PasswordHash == "" {
			if _, err := ReadSecret(c.PasswordFile); err != nil {
				return errors.New("existing browser password is unavailable; enter a new browser password")
			}
		} else {
			c.PasswordFile = ""
		}
	}
	candidate := c
	candidate.AdminKeyFile = filepath.Join(s.state, "credentials", "admin-pending")
	if err := candidate.Validate(); err != nil {
		return err
	}
	if err := ensurePrivateDirectory(s.state); err != nil {
		return err
	}
	credentials := filepath.Join(s.state, "credentials")
	if err := ensurePrivateDirectory(credentials); err != nil {
		return err
	}
	var staged []string
	committed := false
	defer func() {
		if !committed {
			for _, name := range staged {
				_ = os.Remove(name)
			}
		}
	}()
	// An already managed key can be retained byte-for-byte. External files are copied.
	oldAdmin, err := ReadSecret(s.existing.AdminKeyFile)
	if s.found && err == nil && oldAdmin == admin && filepath.Dir(s.existing.AdminKeyFile) == credentials {
		info, e := os.Lstat(s.existing.AdminKeyFile)
		if e != nil || !info.Mode().IsRegular() {
			return errors.New("managed admin key is not a regular file")
		}
		if e = os.Chmod(s.existing.AdminKeyFile, 0600); e != nil {
			return e
		}
		c.AdminKeyFile = s.existing.AdminKeyFile
	} else {
		name, e := writeNewPrivateFile(credentials, "admin-", []byte(admin))
		if e != nil {
			return e
		}
		staged = append(staged, name)
		c.AdminKeyFile = name
	}
	if err = c.Validate(); err != nil {
		return err
	}
	if !s.found {
		signing := filepath.Join(s.state, "signing-key")
		if _, err = os.Lstat(signing); errors.Is(err, fs.ErrNotExist) {
			_, ca := Paths(s.state)
			for _, identityPath := range []string{filepath.Join(s.state, "users.json"), ca} {
				if _, e := os.Lstat(identityPath); e == nil {
					return errors.New("existing identity state has no signing key; recover its configuration before setup")
				}
			}
			data := make([]byte, 32)
			if _, err = rand.Read(data); err != nil {
				return err
			}
			f, e := os.OpenFile(signing, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return e
			}
			staged = append(staged, signing)
			if _, e = f.Write([]byte(hex.EncodeToString(data))); e == nil {
				e = f.Sync()
			}
			e = errors.Join(e, f.Close())
			if e != nil {
				return e
			}
		} else if err != nil {
			return err
		} else {
			info, e := os.Lstat(signing)
			if e != nil || !info.Mode().IsRegular() {
				return errors.New("existing signing key is not a regular file")
			}
			key, e := ReadSecret(signing)
			if e != nil || len(key) != 64 {
				return errors.New("existing signing key is invalid; refusing to replace it")
			}
			if _, e = hex.DecodeString(key); e != nil {
				return errors.New("existing signing key is invalid; refusing to replace it")
			}
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	configStage, err := writeNewPrivateFile(s.state, ".setup-config-", append(data, '\n'))
	if err != nil {
		return err
	}
	staged = append(staged, configStage)
	// Durably stage every config referent before the pointer is switched.
	if err = syncDirectory(credentials); err != nil {
		return err
	}
	if err = syncDirectory(s.state); err != nil {
		return err
	}
	configTarget := filepath.Join(s.state, "config.json")
	if info, e := os.Lstat(configTarget); e == nil && !info.Mode().IsRegular() {
		return errors.New("existing configuration must be a regular file")
	} else if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if err = os.Rename(configStage, configTarget); err != nil {
		return err
	}
	committed = true
	s.committed = true
	if err = syncDirectory(s.state); err != nil {
		return fmt.Errorf("configuration saved but directory sync failed: %w", err)
	}
	s.existing, s.found = c, true
	return nil
}

func ensureStateDirectory(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("state path must be a real directory")
	}
	return nil
}

func readSetupConfig(state string) (Config, error) {
	var c Config
	f, err := os.OpenFile(filepath.Join(state, "config.json"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() {
		return c, errors.New("existing configuration must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, 16*1024*1024+1))
	if err != nil {
		return c, err
	}
	if len(data) > 16*1024*1024 {
		return c, errors.New("existing configuration is too large")
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return c, errors.New("existing configuration is malformed")
	}
	return c, c.Validate()
}

func ensurePrivateDirectory(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("private state path must be a real directory")
	}
	return os.Chmod(path, 0700)
}

func writeNewPrivateFile(directory, pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
