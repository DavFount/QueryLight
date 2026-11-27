package credentials

import (
	"errors"

	"github.com/danieljoos/wincred"
)

func (SystemVault) Get(id string) (string, error) {
	credential, err := wincred.GetGenericCredential(service + "/" + id)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return "", ErrMissing
	}
	if err != nil {
		return "", err
	}
	return string(credential.CredentialBlob), nil
}

func (SystemVault) Set(id, password string) error {
	item := wincred.NewGenericCredential(service + "/" + id)
	item.CredentialBlob = []byte(password)
	item.Persist = wincred.PersistLocalMachine
	return item.Write()
}

func (SystemVault) Delete(id string) error {
	err := wincred.NewGenericCredential(service + "/" + id).Delete()
	if errors.Is(err, wincred.ErrElementNotFound) {
		return ErrMissing
	}
	return err
}
