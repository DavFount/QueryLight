//go:build cgo

package credentials

import (
	"errors"

	"github.com/keybase/go-keychain"
)

func keychainItem(id string) keychain.Item {
	item := keychain.NewItem()
	item.SetSecClass(keychain.SecClassGenericPassword)
	item.SetService(service)
	item.SetAccount(id)
	item.SetSynchronizable(keychain.SynchronizableNo)
	return item
}

func (SystemVault) Get(id string) (string, error) {
	query := keychainItem(id)
	query.SetMatchLimit(keychain.MatchLimitOne)
	query.SetReturnData(true)
	items, err := keychain.QueryItem(query)
	if err != nil {
		return "", keychainError(err)
	}
	if len(items) == 0 {
		return "", ErrMissing
	}
	return string(items[0].Data), nil
}

func (SystemVault) Set(id, password string) error {
	item := keychainItem(id)
	item.SetLabel("Querylight database password")
	item.SetData([]byte(password))
	err := keychain.AddItem(item)
	if errors.Is(err, keychain.ErrorDuplicateItem) {
		update := keychain.NewItem()
		update.SetData([]byte(password))
		err = keychain.UpdateItem(keychainItem(id), update)
	}
	return keychainError(err)
}

func (SystemVault) Delete(id string) error {
	return keychainError(keychain.DeleteItem(keychainItem(id)))
}

func keychainError(err error) error {
	switch {
	case errors.Is(err, keychain.ErrorItemNotFound):
		return ErrMissing
	case errors.Is(err, keychain.ErrorUserCanceled):
		return ErrCancelled
	default:
		return err
	}
}
