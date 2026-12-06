//go:build linux

package workspace

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/atlas-panel/atlas/internal/ipc"
)

type linuxAccount struct {
	Account
	uid uint32
	gid uint32
}

// RegisterHelper provisions only dedicated Atlas users and runs fixed worker
// modes with those users' credentials. Shells receive no service credentials.
func RegisterHelper(s *ipc.Server) {
	var provision sync.Mutex
	s.Register(accountRequest, func(ctx context.Context, req *ipc.Request) (any, error) {
		provision.Lock()
		defer provision.Unlock()
		account, err := lookupAccount(req.UserID)
		var unknown user.UnknownUserError
		if errors.As(err, &unknown) {
			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			name, _ := accountName(req.UserID)
			home := filepath.Join("/home", name)
			if _, err := os.Lstat(home); !os.IsNotExist(err) {
				return nil, errors.New("workspace home already exists or could not be inspected")
			}
			cmd := exec.CommandContext(ctx, "/usr/sbin/useradd", "--create-home", "--home-dir", home,
				"--shell", "/bin/bash", "--user-group", "--password", "!",
				"--expiredate", "1970-01-02", "--comment", accountComment(name),
				"-K", "HOME_MODE=0700", "--", name)
			if output, err := cmd.CombinedOutput(); err != nil {
				log.Printf("workspace: useradd: %v: %s", err, output)
				return nil, errors.New("could not create workspace account")
			}
			account, err = lookupAccount(req.UserID)
		}
		if err != nil {
			return nil, err
		}
		return account.Account, nil
	})
	s.RegisterStream(fileRequest, startWorker("workspace-file"))
	s.RegisterStream(shellRequest, startWorker("workspace-shell"))
}

func accountComment(name string) string { return "Atlas workspace " + name }

func lookupAccount(id string) (linuxAccount, error) {
	name, err := accountName(id)
	if err != nil {
		return linuxAccount{}, err
	}
	u, err := user.Lookup(name)
	if err != nil {
		return linuxAccount{}, err
	}
	uid, uerr := strconv.ParseUint(u.Uid, 10, 32)
	gid, gerr := strconv.ParseUint(u.Gid, 10, 32)
	home := filepath.Join("/home", name)
	if uerr != nil || gerr != nil || uid < 1000 || gid < 1000 ||
		u.Name != accountComment(name) || u.HomeDir != home {
		return linuxAccount{}, errors.New("workspace account failed identity validation")
	}
	info, err := os.Lstat(home)
	if err != nil {
		return linuxAccount{}, errors.New("workspace home is unavailable")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(uid) || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return linuxAccount{}, errors.New("workspace home has unexpected ownership or permissions")
	}
	return linuxAccount{Account: Account{Name: name, Home: home}, uid: uint32(uid), gid: uint32(gid)}, nil
}

func startWorker(mode string) ipc.StreamHandler {
	slots := make(chan struct{}, 32)
	return func(ctx context.Context, req *ipc.Request, conn *net.UnixConn) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			return
		}
		if mode == "workspace-file" {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 75*time.Second)
			defer cancel()
		}
		account, err := lookupAccount(req.UserID)
		if err != nil {
			log.Printf("workspace: worker identity: %v", err)
			return
		}
		exe, err := os.Executable()
		if err != nil {
			log.Printf("workspace: executable: %v", err)
			return
		}
		socket, err := conn.File()
		if err != nil {
			log.Printf("workspace: worker socket: %v", err)
			return
		}
		defer socket.Close()
		cmd := exec.CommandContext(ctx, exe, mode)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = socket, socket, os.Stderr
		cmd.Env = []string{
			"HOME=" + account.Home, "USER=" + account.Name, "LOGNAME=" + account.Name,
			"SHELL=/bin/bash", "PATH=/usr/local/bin:/usr/bin:/bin", "TERM=xterm-256color",
		}
		if mode == "workspace-shell" {
			label := strings.Map(func(r rune) rune {
				if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
					return -1
				}
				return r
			}, req.Username)
			if label != "" {
				// Use a data variable in PS1 so the account label is never shell source.
				// Apply it after the Linux login scripts initialize Bash's prompt.
				cmd.Env = append(cmd.Env, "ATLAS_PROMPT_USER="+label,
					`PROMPT_COMMAND=PS1='${ATLAS_PROMPT_USER}@\h:\w\$ '; unset PROMPT_COMMAND`)
			}
		}
		cmd.Dir = account.Home
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Credential: &syscall.Credential{Uid: account.uid, Gid: account.gid},
			Pdeathsig:  syscall.SIGKILL,
		}
		if err := cmd.Run(); err != nil && ctx.Err() == nil {
			log.Printf("workspace: %s: %v", mode, err)
		}
	}
}

// WorkerConnection reconstructs the private socket inherited from the helper.
func WorkerConnection() (*net.UnixConn, error) {
	if os.Geteuid() < 1000 || os.Getegid() < 1000 {
		return nil, errors.New("workspace worker requires an unprivileged user")
	}
	conn, err := net.FileConn(os.Stdin)
	if err != nil {
		return nil, err
	}
	socket, ok := conn.(*net.UnixConn)
	if !ok {
		conn.Close()
		return nil, fmt.Errorf("workspace worker requires a Unix connection")
	}
	return socket, nil
}
