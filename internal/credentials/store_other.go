//go:build !windows && (!darwin || !cgo)

package credentials

import "errors"

var errUnsupported = errors.New("system credential storage is unavailable")

func (SystemVault) Get(string) (string, error) { return "", errUnsupported }
func (SystemVault) Set(string, string) error   { return errUnsupported }
func (SystemVault) Delete(string) error        { return errUnsupported }
