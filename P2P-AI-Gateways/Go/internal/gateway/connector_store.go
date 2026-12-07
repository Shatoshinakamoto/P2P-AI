// connector_store.go -- the sealed token store of remote MCP connectors (ADR-058 phase CN1).
//
// Each key holder's sign-in to one connector is one record: the OAuth tokens and the service details the
// gateway needs to refresh and revoke them. Records are sealed with AES-256-GCM and kept in memory; with
// GATEWAY_CONNECTOR_STORE_FILE they are also written (sealed) to an owner-only file, atomically.
//
// Inputs: token answers from services (already checked in connector_oauth.go). Outputs: records for the
// gateway's own use. Trust boundary: nothing in here is ever returned by an API, logged or sent to a node.
//
// Security controls:
//   - AES-256-GCM (Go standard library, FIPS 140-3 mode available) with a fresh random 96-bit nonce per seal and
//     additional data binding the record to its key id and connector id, so a record moved to another key or
//     connector does not open (NIST SC-13, SC-28; CWE-311, CWE-312).
//   - The file is written owner-only through writeFileAtomic; a file that does not open with this key, or is not
//     valid, stops start-up rather than being overwritten (fail closed, CWE-636).
//   - Bounded: at most connectorMaxRecords records, each at most connectorMaxRecordBytes (CWE-400).
//
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"time"
)

const (
	connectorMaxRecords     = 100000
	connectorMaxRecordBytes = 32 << 10
	connectorMaxStoreBytes  = 64 << 20
	connectorStoreVersion   = 1
)

// connectorTokens is one sign-in: what a record holds once opened.
type connectorTokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"` // zero = the service gave no lifetime
	Scope        string    `json:"scope,omitempty"`
	// The service details used for refresh and revoke, fixed at sign-in.
	Issuer             string    `json:"issuer"`
	TokenEndpoint      string    `json:"token_endpoint"`
	RevocationEndpoint string    `json:"revocation_endpoint,omitempty"`
	ClientID           string    `json:"client_id"`
	AuthMethod         string    `json:"auth_method"` // none | client_secret_basic | client_secret_post
	ConnectedAt        time.Time `json:"connected_at"`
	// Expired is set when a refresh failed: the person must sign in again.
	Expired bool `json:"expired,omitempty"`
}

type connectorRecordKey struct{ keyID, connID string }

// connectorStore holds sealed records.
type connectorStore struct {
	aead cipher.AEAD
	file string
	mu   sync.Mutex
	recs map[connectorRecordKey][]byte // nonce || ciphertext
	// settings are each key's connector defaults (CN2: connector_trust, connector_approvals). Not secret: they
	// are choices, not credentials, so they are stored as plain values next to the sealed records.
	settings map[string]connectorSettings
}

// Values of connector_trust (ADR-058 C2) and connector_approvals (C3).
const (
	connectorTrustTrusted   = "trusted" // default: trusted or private nodes only
	connectorTrustAny       = "any"     // any node the key may use (the app warns first)
	connectorTrustOwn       = "own"     // private nodes only
	connectorApprovalsOnce  = "reads_once"
	connectorApprovalsEvery = "every_call"
)

// connectorSettings is one key's connector defaults; empty fields mean the defaults.
type connectorSettings struct {
	Trust     string `json:"connector_trust,omitempty"`
	Approvals string `json:"connector_approvals,omitempty"`
}

// validConnectorTrust and validConnectorApprovals are the closed value sets (CWE-20).
func validConnectorTrust(v string) bool {
	return v == connectorTrustTrusted || v == connectorTrustAny || v == connectorTrustOwn
}
func validConnectorApprovals(v string) bool {
	return v == connectorApprovalsOnce || v == connectorApprovalsEvery
}

// settingsOf returns keyID's connector defaults with the defaults filled in.
func (s *connectorStore) settingsOf(keyID string) connectorSettings {
	s.mu.Lock()
	st := s.settings[keyID]
	s.mu.Unlock()
	if !validConnectorTrust(st.Trust) {
		st.Trust = connectorTrustTrusted // SECURITY: an unknown stored value falls back to the safe default
	}
	if !validConnectorApprovals(st.Approvals) {
		st.Approvals = connectorApprovalsOnce
	}
	return st
}

// putSettings stores keyID's connector defaults (both values checked) and saves the file.
func (s *connectorStore) putSettings(keyID string, st connectorSettings) error {
	if !validConnectorTrust(st.Trust) || !validConnectorApprovals(st.Approvals) {
		return errors.New("invalid connector settings")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.settings[keyID]; !exists && len(s.settings) >= connectorMaxRecords {
		return errors.New("the connector store is full")
	}
	s.settings[keyID] = st
	return s.saveLocked()
}

// newConnectorStore builds the store and loads the file when one is set.
func newConnectorStore(key []byte, file string) (*connectorStore, error) {
	if len(key) != 32 {
		return nil, errors.New("the key must be 32 bytes")
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	s := &connectorStore{aead: aead, file: file, recs: map[connectorRecordKey][]byte{}, settings: map[string]connectorSettings{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// aad is the additional data of one record: a version tag, the key id and the connector id.
func connectorAAD(k connectorRecordKey) []byte {
	return []byte("p2p-connector-v1\x00" + k.keyID + "\x00" + k.connID)
}

func (s *connectorStore) seal(k connectorRecordKey, t *connectorTokens) ([]byte, error) {
	plain, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil { // SECURITY: CSPRNG nonce, never reused (NIST SP 800-38D)
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, plain, connectorAAD(k)), nil
}

func (s *connectorStore) open(k connectorRecordKey, sealed []byte) (*connectorTokens, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return nil, errors.New("record too short")
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], connectorAAD(k))
	if err != nil {
		return nil, errors.New("record does not open with this key")
	}
	var t connectorTokens
	if err := json.Unmarshal(plain, &t); err != nil {
		return nil, errors.New("record is not valid")
	}
	return &t, nil
}

// put stores (or replaces) the sign-in of keyID to connID and saves the file.
func (s *connectorStore) put(keyID, connID string, t *connectorTokens) error {
	k := connectorRecordKey{keyID, connID}
	sealed, err := s.seal(k, t)
	if err != nil {
		return err
	}
	if len(sealed) > connectorMaxRecordBytes {
		return errors.New("the service's tokens are too large")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.recs[k]; !exists && len(s.recs) >= connectorMaxRecords {
		return errors.New("the connector store is full")
	}
	s.recs[k] = sealed
	return s.saveLocked()
}

// get opens the sign-in of keyID to connID; nil when there is none.
func (s *connectorStore) get(keyID, connID string) (*connectorTokens, error) {
	k := connectorRecordKey{keyID, connID}
	s.mu.Lock()
	sealed := s.recs[k]
	s.mu.Unlock()
	if sealed == nil {
		return nil, nil
	}
	return s.open(k, sealed)
}

// remove deletes the sign-in and saves the file; it reports whether there was one.
func (s *connectorStore) remove(keyID, connID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := connectorRecordKey{keyID, connID}
	if _, ok := s.recs[k]; !ok {
		return false, nil
	}
	delete(s.recs, k)
	return true, s.saveLocked()
}

// storeFile is the JSON shape of the file: records stay sealed.
type connectorStoreFile struct {
	Version int `json:"version"`
	Records []struct {
		KeyID     string `json:"key_id"`
		Connector string `json:"connector"`
		Sealed    string `json:"sealed"` // base64 of nonce || ciphertext
	} `json:"records"`
	Settings map[string]connectorSettings `json:"settings,omitempty"`
}

func (s *connectorStore) saveLocked() error {
	if s.file == "" {
		return nil
	}
	doc := connectorStoreFile{Version: connectorStoreVersion, Settings: s.settings}
	for k, v := range s.recs {
		doc.Records = append(doc.Records, struct {
			KeyID     string `json:"key_id"`
			Connector string `json:"connector"`
			Sealed    string `json:"sealed"`
		}{k.keyID, k.connID, base64.StdEncoding.EncodeToString(v)})
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.file, b) // SECURITY: owner-only temporary file, fsync, rename (CWE-377)
}

// load reads the file once at start-up. A missing file is a fresh start; anything else wrong stops start-up.
func (s *connectorStore) load() error {
	if s.file == "" {
		return nil
	}
	f, err := os.Open(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("cannot open the file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, connectorMaxStoreBytes+1))
	if err != nil || len(b) > connectorMaxStoreBytes {
		return errors.New("unreadable or too large")
	}
	var doc connectorStoreFile
	if err := json.Unmarshal(b, &doc); err != nil || doc.Version != connectorStoreVersion || len(doc.Records) > connectorMaxRecords {
		return errors.New("not a connector store of this version")
	}
	for _, r := range doc.Records {
		sealed, err := base64.StdEncoding.DecodeString(r.Sealed)
		k := connectorRecordKey{r.KeyID, r.Connector}
		if err != nil || len(sealed) > connectorMaxRecordBytes {
			return errors.New("a record is not valid")
		}
		// SECURITY: every record must open with this key, so a wrong key file is found at start-up, not
		// later by overwriting the records it could not read (CWE-636).
		if _, err := s.open(k, sealed); err != nil {
			return errors.New("a record does not open with GATEWAY_CONNECTOR_KEY_FILE")
		}
		s.recs[k] = sealed
	}
	if len(doc.Settings) > connectorMaxRecords {
		return errors.New("too many settings")
	}
	for keyID, st := range doc.Settings {
		if !validConnectorTrust(st.Trust) || !validConnectorApprovals(st.Approvals) {
			return errors.New("a connector setting is not valid")
		}
		s.settings[keyID] = st
	}
	return nil
}
