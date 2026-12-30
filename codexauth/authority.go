package codexauth

import (
	"context"
	"errors"
)

type callbackAuthorityKey struct{}

func callbackAuthority(ctx context.Context) error {
	if check, ok := ctx.Value(callbackAuthorityKey{}).(func(context.Context) error); ok && check != nil {
		return check(ctx)
	}
	return nil
}
func (m *Manager) BeginWithAuthority(check func(context.Context) error) (string, error) {
	if check == nil {
		return "", errors.New("OAuth 실행 권한이 없습니다")
	}
	if err := check(context.Background()); err != nil {
		return "", err
	}
	return m.begin(check)
}
