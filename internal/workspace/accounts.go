package workspace

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/atlas-panel/atlas/internal/ipc"
)

const (
	accountRequest ipc.Type = "workspace.account"
	fileRequest    ipc.Type = "workspace.file"
	shellRequest   ipc.Type = "workspace.shell"
)

type Account struct {
	Name string
	Home string
}

type Client struct {
	ipc *ipc.Client
}

func NewClient(client *ipc.Client) *Client {
	return &Client{ipc: client}
}

func (c *Client) Ensure(ctx context.Context, id string) (Account, error) {
	var account Account
	err := c.ipc.Call(ctx, ipc.RequestMeta{UserID: id}, accountRequest, nil, &account)
	return account, err
}

// accountName uses all 128 bits of the immutable Atlas account ID and fits
// Linux's 32-character limit. User-supplied display names cannot select an OS user.
func accountName(id string) (string, error) {
	raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil || len(raw) != 16 {
		return "", errors.New("invalid Atlas account ID")
	}
	return "atlas-" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)), nil
}
