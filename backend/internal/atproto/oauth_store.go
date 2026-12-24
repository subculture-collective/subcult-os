package atproto

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	atprotocoloauth "github.com/bluesky-social/indigo/atproto/auth/oauth"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	oauthProtectionKeyBytes = 32
	OAuthRequestLifetime    = 10 * time.Minute
)

var (
	ErrOAuthLinkContext     = errors.New("AT OAuth link requires an authenticated local person")
	ErrOAuthLinkNotFound    = errors.New("AT OAuth link not found")
	ErrOAuthInvalidDID      = errors.New("AT OAuth DID is invalid")
	ErrOAuthRequestNotFound = errors.New("AT OAuth request is missing, expired, or already claimed")
	ErrOAuthSessionNotFound = errors.New("AT OAuth session not found")
	ErrOAuthScopeRejected   = errors.New("AT OAuth session has non-identity scope")
	ErrOAuthLinkRevoked     = errors.New("AT OAuth DID link is not active")
)

type oauthLinkPersonContextKey struct{}

type OAuthStore struct {
	db        *pgxpool.Pool
	aead      cipher.AEAD
	lookupKey []byte
	// prevAEAD is set only during an IDENTITY_PROTECTION_KEY rotation window.
	// It lets open() decrypt payloads sealed before rotation; seal() always
	// uses the current key.
	prevAEAD cipher.AEAD
	now      func() time.Time
}

type OAuthLink struct {
	DID        string
	Handle     string
	VerifiedAt time.Time
}

// WithOAuthLinkPerson binds an authenticated local account to one OAuth start
// request. It never infers account equality from email, handle, or DID.
func WithOAuthLinkPerson(ctx context.Context, personID string) context.Context {
	return context.WithValue(ctx, oauthLinkPersonContextKey{}, strings.TrimSpace(personID))
}

// NewOAuthStore constructs the encrypted persistence adapter required by
// Indigo's ClientAuthStore. Production uses the same deployment root secret as
// canonical identity storage (IDENTITY_PROTECTION_KEY), with a distinct
// derived key domain. previousEncodedKey is optional and, when set, is used
// only to decrypt payloads sealed before a rotation; every write always uses
// the current key.
func NewOAuthStore(db *pgxpool.Pool, encodedKey, previousEncodedKey, developmentSeed string) (*OAuthStore, error) {
	if db == nil {
		return nil, errors.New("AT OAuth store requires a database")
	}
	key, err := decodeOAuthProtectionKey(encodedKey)
	if err != nil {
		if encodedKey != "" {
			return nil, err
		}
		keySum := sha256.Sum256([]byte("subcult-os/development-atproto/" + developmentSeed))
		key = keySum[:]
	}
	aead, err := oauthAEADFromMasterKey(key)
	if err != nil {
		return nil, err
	}
	store := &OAuthStore{
		db: db, aead: aead,
		lookupKey: deriveOAuthKey(key, "state-lookup"),
		now:       func() time.Time { return time.Now().UTC() },
	}
	if previous := strings.TrimSpace(previousEncodedKey); previous != "" {
		previousKey, err := decodeOAuthProtectionKey(previous)
		if err != nil {
			return nil, fmt.Errorf("previous AT OAuth protection key: %w", err)
		}
		prevAEAD, err := oauthAEADFromMasterKey(previousKey)
		if err != nil {
			return nil, fmt.Errorf("previous AT OAuth protection key: %w", err)
		}
		store.prevAEAD = prevAEAD
	}
	return store, nil
}

func oauthAEADFromMasterKey(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(deriveOAuthKey(key, "payload-encryption"))
	if err != nil {
		return nil, fmt.Errorf("create AT OAuth cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create AT OAuth AEAD: %w", err)
	}
	return aead, nil
}

func (s *OAuthStore) SaveAuthRequestInfo(ctx context.Context, info atprotocoloauth.AuthRequestData) error {
	personID, _ := ctx.Value(oauthLinkPersonContextKey{}).(string)
	if personID == "" {
		return ErrOAuthLinkContext
	}
	if !identityOnlyScopes(info.Scopes) {
		return ErrOAuthScopeRejected
	}
	if strings.TrimSpace(info.State) == "" {
		return errors.New("AT OAuth state is required")
	}
	payload, err := s.seal("request:"+info.State, info)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `
		insert into atproto_oauth_requests (
			state_hash, person_id, payload_ciphertext, expires_at
		) values ($1, $2, $3, $4)
	`, s.stateHash(info.State), personID, payload, s.now().Add(OAuthRequestLifetime)); err != nil {
		return fmt.Errorf("save AT OAuth request: %w", err)
	}
	return nil
}

// GetAuthRequestInfo atomically claims a request. A callback state can be read
// only once, even if concurrent callbacks race. Expiry is enforced by SQL.
func (s *OAuthStore) GetAuthRequestInfo(ctx context.Context, state string) (*atprotocoloauth.AuthRequestData, error) {
	var payload []byte
	err := s.db.QueryRow(ctx, `
		update atproto_oauth_requests
		set claimed_at = $2
		where state_hash = $1
		  and claimed_at is null
		  and expires_at > $2
		returning payload_ciphertext
	`, s.stateHash(state), s.now()).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOAuthRequestNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("claim AT OAuth request: %w", err)
	}
	var info atprotocoloauth.AuthRequestData
	if err := s.open("request:"+state, payload, &info); err != nil {
		return nil, err
	}
	if info.State != state {
		return nil, errors.New("AT OAuth request state mismatch")
	}
	return &info, nil
}

func (s *OAuthStore) DeleteAuthRequestInfo(ctx context.Context, state string) error {
	if _, err := s.db.Exec(ctx, `delete from atproto_oauth_requests where state_hash = $1`, s.stateHash(state)); err != nil {
		return fmt.Errorf("delete AT OAuth request: %w", err)
	}
	return nil
}

// DeleteExpiredRequests removes request secrets that can no longer be claimed.
// It is safe to call concurrently with callback processing because expiry and
// claiming are decided by the database.
func (s *OAuthStore) DeleteExpiredRequests(ctx context.Context) (int64, error) {
	result, err := s.db.Exec(ctx, `delete from atproto_oauth_requests where expires_at <= $1`, s.now())
	if err != nil {
		return 0, fmt.Errorf("delete expired AT OAuth requests: %w", err)
	}
	return result.RowsAffected(), nil
}

func (s *OAuthStore) SaveSession(ctx context.Context, session atprotocoloauth.ClientSessionData) error {
	if !identityOnlyScopes(session.Scopes) {
		return ErrOAuthScopeRejected
	}
	if session.AccountDID == "" || strings.TrimSpace(session.SessionID) == "" {
		return errors.New("AT OAuth session DID and ID are required")
	}
	parsedDID, err := syntax.ParseDID(session.AccountDID.String())
	if err != nil || parsedDID != session.AccountDID {
		return errors.New("AT OAuth session DID is invalid")
	}
	payload, err := s.seal(sessionAAD(session.AccountDID, session.SessionID), session)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin AT OAuth session save: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockOAuthDID(ctx, tx, session.AccountDID.String()); err != nil {
		return err
	}

	var personID string
	existingSession := true
	err = tx.QueryRow(ctx, `
		select person_id
		from atproto_oauth_sessions
		where did = $1 and session_id = $2
	`, session.AccountDID.String(), session.SessionID).Scan(&personID)
	if errors.Is(err, pgx.ErrNoRows) {
		existingSession = false
		// A refresh may finish after unlink removed the active session. Retain
		// the rotated credentials for revocation without resurrecting access.
		// Clearing the lease fences acknowledgements of the older payload.
		result, queueErr := tx.Exec(ctx, `
			update atproto_oauth_revocations
			set payload_ciphertext = $3, status = 'pending', attempts = 0,
			    next_attempt_at = $4, updated_at = $4,
			    lease_until = null, lease_token = null, last_error_code = null
			where did = $1 and session_id = $2 and expires_at > $4
		`, session.AccountDID.String(), session.SessionID, payload, s.now())
		if queueErr != nil {
			return fmt.Errorf("retain late AT OAuth rotation: %w", queueErr)
		}
		if result.RowsAffected() == 1 {
			if err := tx.Commit(ctx); err != nil {
				return fmt.Errorf("commit late AT OAuth rotation: %w", err)
			}
			return ErrOAuthLinkRevoked
		}
		err = tx.QueryRow(ctx, `
			select person_id
			from atproto_oauth_requests
			where state_hash = $1 and claimed_at is not null and expires_at > $2
			for update
		`, s.stateHash(session.SessionID), s.now()).Scan(&personID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOAuthLinkContext
	}
	if err != nil {
		return fmt.Errorf("resolve AT OAuth session person: %w", err)
	}

	if existingSession {
		var active bool
		if err := tx.QueryRow(ctx, `
			select person_id = $1 and status = 'active'
			from did_links where did = $2
		`, personID, session.AccountDID.String()).Scan(&active); err != nil {
			return fmt.Errorf("verify AT OAuth DID link: %w", err)
		}
		if !active {
			return ErrOAuthLinkRevoked
		}
	} else {
		result, err := tx.Exec(ctx, `
			insert into did_links (person_id, did, status, verified_at)
			values ($1, $2, 'active', $3)
			on conflict (did) do update
			set status = 'active', verified_at = excluded.verified_at,
				revoked_at = null, updated_at = excluded.verified_at
			where did_links.person_id = excluded.person_id
		`, personID, session.AccountDID.String(), s.now())
		if err != nil {
			return fmt.Errorf("link AT OAuth DID: %w", err)
		}
		if result.RowsAffected() != 1 {
			return errors.New("AT OAuth DID is linked to another account")
		}
	}

	if _, err := tx.Exec(ctx, `
		insert into atproto_oauth_sessions (
			person_id, did, session_id, payload_ciphertext
		) values ($1, $2, $3, $4)
		on conflict (did, session_id) do update
		set payload_ciphertext = excluded.payload_ciphertext, updated_at = $5
		where atproto_oauth_sessions.person_id = excluded.person_id
	`, personID, session.AccountDID.String(), session.SessionID, payload, s.now()); err != nil {
		return fmt.Errorf("save AT OAuth session: %w", err)
	}
	if _, err := tx.Exec(ctx, `delete from atproto_oauth_requests where state_hash = $1`, s.stateHash(session.SessionID)); err != nil {
		return fmt.Errorf("consume AT OAuth request: %w", err)
	}
	if !existingSession {
		if _, err := tx.Exec(ctx, `
			insert into auth_audit_events (person_id, event_type)
			values ($1, 'atproto_did_linked')
		`, personID); err != nil {
			return fmt.Errorf("audit AT OAuth DID link: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit AT OAuth session: %w", err)
	}
	return nil
}

func (s *OAuthStore) GetSession(ctx context.Context, did syntax.DID, sessionID string) (*atprotocoloauth.ClientSessionData, error) {
	var payload []byte
	err := s.db.QueryRow(ctx, `
		select s.payload_ciphertext
		from atproto_oauth_sessions s
		join did_links l on l.did = s.did and l.person_id = s.person_id
		where s.did = $1 and s.session_id = $2 and l.status = 'active'
	`, did.String(), sessionID).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOAuthSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load AT OAuth session: %w", err)
	}
	var session atprotocoloauth.ClientSessionData
	if err := s.open(sessionAAD(did, sessionID), payload, &session); err != nil {
		return nil, err
	}
	if session.AccountDID != did || session.SessionID != sessionID {
		return nil, errors.New("AT OAuth session identity mismatch")
	}
	return &session, nil
}

func (s *OAuthStore) DeleteSession(ctx context.Context, did syntax.DID, sessionID string) error {
	if _, err := s.db.Exec(ctx, `
		delete from atproto_oauth_sessions where did = $1 and session_id = $2
	`, did.String(), sessionID); err != nil {
		return fmt.Errorf("delete AT OAuth session: %w", err)
	}
	return nil
}

func (s *OAuthStore) ListActiveLinks(ctx context.Context, personID string) ([]OAuthLink, error) {
	rows, err := s.db.Query(ctx, `
		select did, coalesce(handle, ''), verified_at
		from did_links
		where person_id = $1 and status = 'active'
		order by verified_at desc, did
	`, personID)
	if err != nil {
		return nil, fmt.Errorf("list AT OAuth links: %w", err)
	}
	defer rows.Close()
	links := make([]OAuthLink, 0)
	for rows.Next() {
		var link OAuthLink
		if err := rows.Scan(&link.DID, &link.Handle, &link.VerifiedAt); err != nil {
			return nil, fmt.Errorf("scan AT OAuth link: %w", err)
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read AT OAuth links: %w", err)
	}
	return links, nil
}

// RevokeLocalLink atomically disables local access and transfers encrypted
// credentials into a durable revocation outbox. Network work happens later.
func (s *OAuthStore) RevokeLocalLink(ctx context.Context, personID, rawDID string) error {
	did, err := syntax.ParseDID(strings.TrimSpace(rawDID))
	if err != nil {
		return ErrOAuthInvalidDID
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin AT OAuth unlink: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockOAuthDID(ctx, tx, did.String()); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `
		update did_links
		set status = 'revoked', revoked_at = $3, updated_at = $3
		where person_id = $1 and did = $2 and status = 'active'
	`, personID, did.String(), s.now())
	if err != nil {
		return fmt.Errorf("revoke AT OAuth DID link: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrOAuthLinkNotFound
	}
	if _, err := tx.Exec(ctx, `
		insert into atproto_oauth_revocations
			(person_id, did, session_id, payload_ciphertext)
		select person_id, did, session_id, payload_ciphertext
		from atproto_oauth_sessions where person_id = $1 and did = $2
	`, personID, did.String()); err != nil {
		return fmt.Errorf("queue AT OAuth revocation: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		delete from atproto_oauth_sessions where person_id = $1 and did = $2
	`, personID, did.String()); err != nil {
		return fmt.Errorf("delete AT OAuth sessions: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		insert into auth_audit_events (person_id, event_type)
		values ($1, 'atproto_did_unlinked')
	`, personID); err != nil {
		return fmt.Errorf("audit AT OAuth unlink: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit AT OAuth unlink: %w", err)
	}
	return nil
}

// Serializes session persistence and unlink even when no session row exists.
// Hash collisions only serialize unrelated DIDs; they cannot grant access.
func lockOAuthDID(ctx context.Context, tx pgx.Tx, did string) error {
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, did); err != nil {
		return fmt.Errorf("lock AT OAuth DID: %w", err)
	}
	return nil
}

func identityOnlyScopes(scopes []string) bool {
	return len(scopes) == 1 && scopes[0] == "atproto"
}

func sessionAAD(did syntax.DID, sessionID string) string {
	return "session:" + did.String() + ":" + sessionID
}

func (s *OAuthStore) seal(aad string, value any) ([]byte, error) {
	plaintext, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode AT OAuth secret: %w", err)
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate AT OAuth nonce: %w", err)
	}
	return s.aead.Seal(nonce, nonce, plaintext, []byte(aad)), nil
}

// open decrypts with the current key first, then the previous key during a
// rotation window. Wrong keys and tampered ciphertext both fail.
func (s *OAuthStore) open(aad string, ciphertext []byte, value any) error {
	plaintext, err := openWithOAuthAEAD(s.aead, aad, ciphertext)
	if err != nil && s.prevAEAD != nil {
		plaintext, err = openWithOAuthAEAD(s.prevAEAD, aad, ciphertext)
	}
	if err != nil {
		return errors.New("decrypt AT OAuth secret")
	}
	if err := json.Unmarshal(plaintext, value); err != nil {
		return fmt.Errorf("decode AT OAuth secret: %w", err)
	}
	return nil
}

func openWithOAuthAEAD(aead cipher.AEAD, aad string, ciphertext []byte) ([]byte, error) {
	nonceSize := aead.NonceSize()
	if len(ciphertext) <= nonceSize {
		return nil, errors.New("invalid encrypted AT OAuth secret")
	}
	return aead.Open(nil, ciphertext[:nonceSize], ciphertext[nonceSize:], []byte(aad))
}

// sealedWithCurrentKey reports whether ciphertext already decrypts under the
// current key, so a re-encryption sweep can skip rows that need no work.
func (s *OAuthStore) sealedWithCurrentKey(aad string, ciphertext []byte) bool {
	_, err := openWithOAuthAEAD(s.aead, aad, ciphertext)
	return err == nil
}

func (s *OAuthStore) stateHash(state string) string {
	mac := hmac.New(sha256.New, s.lookupKey)
	_, _ = mac.Write([]byte(state))
	return hex.EncodeToString(mac.Sum(nil))
}

func deriveOAuthKey(master []byte, purpose string) []byte {
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte("subcult-os/atproto-oauth/" + purpose))
	return mac.Sum(nil)
}

func decodeOAuthProtectionKey(encoded string) ([]byte, error) {
	if encoded == "" {
		return nil, errors.New("AT OAuth protection key is required")
	}
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := encoding.DecodeString(encoded)
		if err == nil && len(decoded) == oauthProtectionKeyBytes {
			return decoded, nil
		}
	}
	return nil, errors.New("AT OAuth protection key must decode to 32 bytes")
}

var _ atprotocoloauth.ClientAuthStore = (*OAuthStore)(nil)
