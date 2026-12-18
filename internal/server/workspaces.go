package server

import (
	"context"
	"log"
	"net/http"

	"github.com/atlas-panel/atlas/internal/filemanager"
	"github.com/atlas-panel/atlas/internal/workspace"
)

type filesystemContextKey struct{}

func (s *Server) filesystem(r *http.Request) filemanager.Filesystem {
	if files, ok := r.Context().Value(filesystemContextKey{}).(filemanager.Filesystem); ok {
		return files
	}
	if s.opts.Workspaces != nil || s.opts.Files == nil {
		return nil
	}
	return s.opts.Files
}

// withFileIdentity applies after HTTP authentication. Linux workers enforce
// the account's OS rights even when the panel account has elevated Atlas access.
func (s *Server) withFileIdentity(next http.Handler) http.Handler {
	if s.opts.Workspaces == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := userFromContext(r).UserID
		account, err := s.ensureWorkspace(r.Context(), id)
		if err != nil {
			log.Printf("server: file workspace: %v", err)
			writeError(w, http.StatusServiceUnavailable, "Linux workspace unavailable")
			return
		}
		files := s.opts.Workspaces.Files(r.Context(), id, account)
		ctx := context.WithValue(r.Context(), filesystemContextKey{}, files)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) ensureWorkspace(ctx context.Context, id string) (workspace.Account, error) {
	account, err := s.opts.Workspaces.Ensure(ctx, id)
	if err != nil {
		return account, err
	}
	if err := s.opts.Store.SetLinuxUser(id, account.Name); err != nil {
		return account, err
	}
	return account, nil
}

func (s *Server) provisionWorkspace(ctx context.Context, userID string) {
	if s.opts.Workspaces != nil {
		if _, err := s.ensureWorkspace(ctx, userID); err != nil {
			log.Printf("server: provision Linux workspace for %s: %v", userID, err)
		}
	}
}
