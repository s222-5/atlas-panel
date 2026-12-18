package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// SetupManager handles the one-time initial setup flow.
type SetupManager struct {
	mu       sync.Mutex
	digest   [sha256.Size]byte
	deadline time.Time
	timer    *time.Timer
	delivery string
	store    *db.Store
	dataDir  string
}

// NewSetupManager creates a SetupManager.
func NewSetupManager(store *db.Store, dataDir string) *SetupManager {
	return &SetupManager{store: store, dataDir: dataDir}
}

const setupLifetime = 15 * time.Minute

// GenerateSetupToken is used by in-process fixtures. Only the digest is retained.
func (sm *SetupManager) GenerateSetupToken() (string, error) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.generate()
}

func (sm *SetupManager) generate() (string, error) {
	if err := sm.clear(); err != nil {
		return "", err
	}
	words := make([]string, 6)
	for i := range words {
		var b [1]byte
		rand.Read(b[:])
		words[i] = setupWordList[int(b[0])%len(setupWordList)]
	}
	token := strings.Join(words, "-")
	sm.digest = sha256.Sum256([]byte(token))
	sm.deadline = time.Now().Add(setupLifetime)
	return token, nil
}

// PrepareSetup runs under the exclusive data directory lock, before HTTPS.
// A fresh process never honors the previous process's token.
func (sm *SetupManager) PrepareSetup(runtimeDir string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if err := sm.clear(); err != nil {
		return err
	}
	path := filepath.Join(runtimeDir, "setup.token")
	for _, stale := range []string{path, filepath.Join(sm.dataDir, "db", "setup.json")} {
		if err := os.Remove(stale); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	users, err := sm.store.ListUsers()
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.Role == models.RoleSuperuser {
			return nil
		}
	}
	token, err := sm.generate()
	if err != nil {
		return err
	}
	// The creating descriptor can write even though subsequent opens
	// require DAC override. Standalone development uses the invoking user.
	mode := os.FileMode(0600)
	if runtimeDir != "" && runtimeDir != sm.dataDir {
		mode = 0
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		sm.clear()
		return err
	}
	sm.delivery = path
	_, err = f.WriteString(token + "\n")
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		sm.clear()
		return err
	}
	sm.timer = time.AfterFunc(time.Until(sm.deadline), func() {
		sm.mu.Lock()
		defer sm.mu.Unlock()
		if !time.Now().Before(sm.deadline) {
			sm.clear()
		}
	})
	return nil
}

// clear must run with mu held. Revoke even if cleanup fails.
func (sm *SetupManager) clear() error {
	sm.deadline = time.Time{}
	sm.digest = [sha256.Size]byte{}
	if sm.timer != nil {
		sm.timer.Stop()
		sm.timer = nil
	}
	if sm.delivery != "" {
		if err := os.Remove(sm.delivery); err != nil && !os.IsNotExist(err) {
			log.Print("auth: setup file cleanup failed")
			return err
		}
		sm.delivery = ""
	}
	return nil
}

func (sm *SetupManager) Close() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.clear()
}

// ValidateSetupToken serializes comparison and consumption across HTTP requests.
func (sm *SetupManager) ValidateSetupToken(token string) bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if !time.Now().Before(sm.deadline) {
		sm.clear()
		return false
	}
	hash := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(hash[:], sm.digest[:]) != 1 {
		return false
	}
	return sm.clear() == nil
}

// CreateSuperuser creates the initial superuser account.
func (sm *SetupManager) CreateSuperuser(username, password string) (*models.User, error) {
	hash, err := HashPasswordArgon2id(password)
	if err != nil {
		return nil, err
	}
	codes, err := GenerateRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	user := models.User{
		ID:            models.GenerateID(),
		Username:      username,
		PasswordHash:  hash, // argon2id PHC string embeds the salt
		Role:          models.RoleSuperuser,
		RecoveryCodes: codes,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := sm.store.CreateUser(user); err != nil {
		return nil, err
	}
	return &user, nil
}

// IsSetupComplete returns true if at least one superuser exists.
func (sm *SetupManager) IsSetupComplete() bool {
	users, err := sm.store.ListUsers()
	if err != nil {
		return false
	}
	for _, u := range users {
		if u.Role == models.RoleSuperuser {
			return true
		}
	}
	return false
}

// setupWordList is a small 128-word list for generating memorable setup tokens.
var setupWordList = []string{
	"alpha", "atlas", "badge", "blade", "brave", "cargo", "cedar", "chain",
	"cloud", "cobra", "coral", "crane", "crown", "delta", "draft", "eagle",
	"ember", "epoch", "fable", "field", "flame", "fleet", "forge", "frost",
	"gamma", "giant", "globe", "grace", "guard", "haven", "heart", "honor",
	"index", "ivory", "jewel", "karma", "knot", "lance", "latch", "lever",
	"light", "lunar", "magic", "maple", "marsh", "metal", "micro", "mount",
	"nerve", "noble", "north", "ocean", "omega", "onion", "orbit", "otter",
	"panda", "panel", "pearl", "phase", "pilot", "pixel", "plant", "plaza",
	"plume", "point", "polar", "power", "prism", "pulse", "quake", "quest",
	"radar", "rapid", "raven", "realm", "relay", "ridge", "river", "robin",
	"rover", "royal", "saint", "scale", "scout", "shade", "shark", "shell",
	"shore", "sigma", "slate", "solar", "spark", "spoke", "staff", "stamp",
	"steam", "steel", "stone", "storm", "surge", "swift", "table", "thorn",
	"tiger", "titan", "token", "tower", "trace", "trend", "tulip", "ultra",
	"unity", "valve", "vault", "venom", "vigor", "vivid", "vocal", "watch",
	"whale", "wheat", "world", "wrist", "yacht", "youth", "zebra", "zenith",
}
