package app

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// open creates a session and its first token pair.
func (s *Service) open(ctx context.Context, userID, orgID string, now time.Time) (TokenPair, error) {
	sid, err := s.IDs.New(now)
	if err != nil {
		return TokenPair{}, err
	}
	access, ad, err := s.Tokens.New()
	if err != nil {
		return TokenPair{}, err
	}
	refresh, rd, err := s.Tokens.New()
	if err != nil {
		return TokenPair{}, err
	}
	pair := TokenPair{Access: access, AccessExpires: now.Add(s.cfg.AccessTTL), Refresh: refresh, RefreshExpires: now.Add(s.cfg.RefreshTTL)}
	if err := s.Sessions.Create(ctx, NewSession{ID: sid, UserID: userID, OrganizationID: orgID,
		AccessDigest: ad, AccessExpiresAt: pair.AccessExpires, RefreshDigest: rd, RefreshExpiresAt: pair.RefreshExpires, Now: now}); err != nil {
		return TokenPair{}, fmt.Errorf("session: create: %w", err)
	}
	return pair, nil
}

// Authenticate resolves an access token. A token is valid strictly before its expiry instant.
// A store failure is returned as an error, never as a pass.
func (s *Service) Authenticate(ctx context.Context, accessToken string) (SessionView, error) {
	if accessToken == "" {
		return SessionView{}, ErrTokenInvalid
	}
	v, err := s.Sessions.ByAccessDigest(ctx, s.Tokens.Digest(accessToken))
	if errors.Is(err, ErrNotFound) {
		return SessionView{}, ErrTokenInvalid
	}
	if err != nil {
		return SessionView{}, fmt.Errorf("authenticate: %w", err)
	}
	if !s.Clock.Now().Before(v.AccessExpiresAt) {
		return SessionView{}, ErrTokenInvalid
	}
	return v, nil
}

// Refresh swaps a refresh token for a new pair. Presenting a used token revokes its session.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, SessionView, error) {
	if refreshToken == "" {
		return TokenPair{}, SessionView{}, ErrTokenInvalid
	}
	now := s.Clock.Now()
	access, ad, err := s.Tokens.New()
	if err != nil {
		return TokenPair{}, SessionView{}, err
	}
	refresh, rd, err := s.Tokens.New()
	if err != nil {
		return TokenPair{}, SessionView{}, err
	}
	pair := TokenPair{Access: access, AccessExpires: now.Add(s.cfg.AccessTTL), Refresh: refresh, RefreshExpires: now.Add(s.cfg.RefreshTTL)}
	v, err := s.Sessions.Rotate(ctx, RotateRequest{
		OldRefreshDigest: s.Tokens.Digest(refreshToken),
		NewAccessDigest:  ad, NewAccessExpires: pair.AccessExpires,
		NewRefreshDigest: rd, NewRefreshExpiry: pair.RefreshExpires, Now: now,
	})
	switch {
	case errors.Is(err, ErrTokenReused):
		s.record(ctx, Event{Kind: EventRefreshReuse})
		return TokenPair{}, SessionView{}, ErrTokenInvalid
	case errors.Is(err, ErrTokenInvalid):
		return TokenPair{}, SessionView{}, ErrTokenInvalid
	case err != nil:
		return TokenPair{}, SessionView{}, fmt.Errorf("refresh: %w", err)
	}
	return pair, v, nil
}

// Logout ends the session an access or refresh token belongs to, and no other. Tokens that
// match nothing are ignored: logging out twice is not an error.
func (s *Service) Logout(ctx context.Context, accessToken, refreshToken string) error {
	if accessToken != "" {
		v, err := s.Sessions.ByAccessDigest(ctx, s.Tokens.Digest(accessToken))
		switch {
		case err == nil:
			if err := s.Sessions.Revoke(ctx, v.SessionID); err != nil {
				return fmt.Errorf("logout: %w", err)
			}
			return nil
		case !errors.Is(err, ErrNotFound):
			return fmt.Errorf("logout: %w", err)
		}
	}
	if refreshToken != "" {
		if err := s.Sessions.RevokeByRefreshDigest(ctx, s.Tokens.Digest(refreshToken)); err != nil {
			return fmt.Errorf("logout: %w", err)
		}
	}
	return nil
}
