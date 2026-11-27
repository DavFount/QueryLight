// Package credentials stores Querylight passwords in the OS credential vault.
package credentials

import "errors"

const service = "Querylight.database"
const MaxPasswordBytes = 2560 // Windows CRED_MAX_CREDENTIAL_BLOB_SIZE.

var ErrMissing = errors.New("saved password is missing")
var ErrCancelled = errors.New("credential request cancelled")

type Vault interface {
	Get(id string) (string, error)
	Set(id, password string) error
	Delete(id string) error
}

type SystemVault struct{}
