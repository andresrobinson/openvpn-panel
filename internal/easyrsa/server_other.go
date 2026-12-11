//go:build !linux

package easyrsa

import (
	"context"
	"errors"
)

func (h *Helper) Serve(ctx context.Context) error {
	return errors.New("the certificate helper runs on Linux only")
}
