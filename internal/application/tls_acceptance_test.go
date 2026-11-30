package application

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgproto3"
)

// This is a loopback PostgreSQL protocol fixture, not a live database. It tests
// the application's real TLS/auth/ping/version path without altering OS trust.
// Each client runs in its own process with only the disposable CA trusted.
func TestPostgreSQLCertificateVerification(t *testing.T) {
	for _, scenario := range []string{"trusted", "unknown-ca", "wrong-host", "expired", "plaintext-refusal"} {
		t.Run(scenario, func(t *testing.T) {
			root, cert := acceptanceCertificate(t, scenario == "expired")
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			var encrypted atomic.Bool
			done := make(chan struct{})
			go func() {
				defer close(done)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
				backend := pgproto3.NewBackend(conn, conn)
				message, err := backend.ReceiveStartupMessage()
				if err != nil {
					return
				}
				if _, ok := message.(*pgproto3.SSLRequest); !ok {
					return
				}
				if scenario == "plaintext-refusal" {
					_, _ = io.WriteString(conn, "N")
					return
				}
				if _, err = io.WriteString(conn, "S"); err != nil {
					return
				}
				secure := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
				if err = secure.Handshake(); err != nil {
					return
				}
				encrypted.Store(true)
				backend = pgproto3.NewBackend(secure, secure)
				if _, err = backend.ReceiveStartupMessage(); err != nil {
					return
				}
				backend.Send(&pgproto3.AuthenticationOk{})
				backend.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "17.12"})
				backend.Send(&pgproto3.BackendKeyData{ProcessID: 1, SecretKey: []byte{0, 0, 0, 2}})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if err = backend.Flush(); err != nil {
					return
				}
				for {
					message, err := backend.Receive()
					if err != nil {
						return
					}
					fields := []pgproto3.FieldDescription{{Name: []byte("version"), DataTypeOID: 25, DataTypeSize: -1, TypeModifier: -1}}
					switch message.(type) {
					case *pgproto3.Query:
						backend.Send(&pgproto3.RowDescription{Fields: fields})
						backend.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("PostgreSQL 17.12 TLS fixture")}})
						backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
						backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					case *pgproto3.Parse:
						backend.Send(&pgproto3.ParseComplete{})
					case *pgproto3.Describe:
						backend.Send(&pgproto3.ParameterDescription{})
						backend.Send(&pgproto3.RowDescription{Fields: fields})
					case *pgproto3.Bind:
						backend.Send(&pgproto3.BindComplete{})
					case *pgproto3.Execute:
						backend.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("PostgreSQL 17.12 TLS fixture")}})
						backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
					case *pgproto3.Sync:
						backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					case *pgproto3.Close:
						backend.Send(&pgproto3.CloseComplete{})
					case *pgproto3.Terminate:
						return
					}
					if err = backend.Flush(); err != nil {
						return
					}
				}
			}()
			host := "localhost"
			if scenario == "wrong-host" {
				host = "127.0.0.1"
			}
			if scenario == "unknown-ca" {
				root, _ = acceptanceCertificate(t, false)
			}
			path := filepath.Join(t.TempDir(), "fixture-ca.pem")
			if err = os.WriteFile(path, root, 0600); err != nil {
				t.Fatal(err)
			}
			command := exec.Command(os.Args[0], "-test.run=^TestTLSClientProbe$", "-test.timeout=15s")
			command.Env = append(os.Environ(), "QUERYLIGHT_TLS_PROBE=1", "QUERYLIGHT_TLS_PROBE_CA="+path,
				"QUERYLIGHT_TLS_PROBE_HOST="+host, "QUERYLIGHT_TLS_PROBE_PORT="+strconv.Itoa(listener.Addr().(*net.TCPAddr).Port),
				"QUERYLIGHT_TLS_PROBE_EXPECT="+strconv.FormatBool(scenario == "trusted"), "GODEBUG=x509usefallbackroots=1")
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("isolated TLS probe failed: %s", output)
			}
			_ = listener.Close()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("TLS fixture did not release connection")
			}
			if scenario == "trusted" && !encrypted.Load() {
				t.Fatal("successful connection was not encrypted")
			}
		})
	}
}

func TestTLSClientProbe(t *testing.T) {
	if os.Getenv("QUERYLIGHT_TLS_PROBE") != "1" {
		t.Skip("isolated loopback helper")
	}
	data, err := os.ReadFile(os.Getenv("QUERYLIGHT_TLS_PROBE_CA"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(data) {
		t.Fatal("invalid fixture CA")
	}
	x509.SetFallbackRoots(roots)
	port, err := strconv.Atoi(os.Getenv("QUERYLIGHT_TLS_PROBE_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(context.Background())
	defer service.Shutdown()
	reply := service.Connect(ConnectionConfig{Engine: enginePostgres, Host: os.Getenv("QUERYLIGHT_TLS_PROBE_HOST"), Port: port,
		User: "synthetic-fixture", Database: "fixture", TLS: true}, true)
	if os.Getenv("QUERYLIGHT_TLS_PROBE_EXPECT") == "true" {
		if reply.Error != nil {
			t.Fatalf("trusted encrypted Test Connection failed: %+v", reply.Error)
		}
		if reply.Connection == nil || !reply.Connection.TLS || reply.Connection.ID != "" || service.HasOpenWork() {
			t.Fatal("TLS probe retained work or lost verification metadata")
		}
	} else if reply.Error == nil {
		t.Fatal("invalid certificate or TLS refusal was accepted")
	}
}

func acceptanceCertificate(t *testing.T, expired bool) ([]byte, tls.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Disposable Querylight test CA"},
		NotBefore: now.Add(-48 * time.Hour), NotAfter: now.Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{"localhost"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	if expired {
		leaf.NotBefore = now.Add(-24 * time.Hour)
		leaf.NotAfter = now.Add(-time.Hour)
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER})
	cert, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	return rootPEM, cert
}
