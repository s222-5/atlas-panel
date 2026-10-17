package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atlas-panel/atlas/internal/db"
	"github.com/atlas-panel/atlas/internal/models"
)

// SetupManager handles the one-time initial setup flow.
type SetupManager struct {
	store   *db.Store
	dataDir string
}

// NewSetupManager creates a SetupManager.
func NewSetupManager(store *db.Store, dataDir string) *SetupManager {
	return &SetupManager{store: store, dataDir: dataDir}
}

// setupFile holds the hashed one-time setup token.
type setupFile struct {
	TokenHash string    `json:"token_hash"`
	CreatedAt time.Time `json:"created_at"`
	Used      bool      `json:"used"`
}

func (sm *SetupManager) setupPath() string {
	return filepath.Join(sm.dataDir, "db", "setup.json")
}

// GenerateSetupToken creates a 6-word setup token from a small word list,
// stores the SHA-256 hash, and returns the plaintext token.
func (sm *SetupManager) GenerateSetupToken() (string, error) {
	words := make([]string, 6)
	for i := range words {
		b := make([]byte, 1)
		if _, err := rand.Read(b); err != nil {
			return "", fmt.Errorf("auth: random for setup token: %w", err)
		}
		words[i] = setupWordList[int(b[0])%len(setupWordList)]
	}

	token := strings.Join(words, "-")
	hash := sha256.Sum256([]byte(token))

	sf := setupFile{
		TokenHash: hex.EncodeToString(hash[:]),
		CreatedAt: time.Now(),
		Used:      false,
	}
	data, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(sm.setupPath(), data, 0600); err != nil {
		return "", fmt.Errorf("auth: write setup token: %w", err)
	}
	return token, nil
}

// ValidateSetupToken checks and invalidates a one-time setup token.
func (sm *SetupManager) ValidateSetupToken(token string) bool {
	data, err := os.ReadFile(sm.setupPath())
	if err != nil {
		return false
	}
	var sf setupFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return false
	}
	if sf.Used {
		return false
	}
	hash := sha256.Sum256([]byte(token))
	if hex.EncodeToString(hash[:]) != sf.TokenHash {
		return false
	}
	// Invalidate.
	sf.Used = true
	if updated, err := json.MarshalIndent(sf, "", "  "); err == nil {
		_ = os.WriteFile(sm.setupPath(), updated, 0600)
	}
	return true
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
