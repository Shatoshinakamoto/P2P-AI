// shared_nodes.go: gateway replicas phase 1 (docs/features/gateway-replicas.md, section 3): node approvals and the
// node command-signing key shared through Redis, so with GATEWAY_REDIS_URL every replica routes the same approved
// nodes and signs commands with the same key.
//
// Redis layout (P = the configured prefix; names are fixed, never request-derived):
//
//	P:nodeappr       HASH    peer id (40 hex) -> one approval as JSON (node_approval.go, nodeApproval)
//	P:nodeappr:ver   STRING  a counter raised by every change; replicas reload the hash only when it moved
//	P:nodekey        STRING  the public key (64 hex) of the node command-signing key of this deployment
//
// How it is used:
//   - Approvals: an admin call on any replica writes the hash and raises the counter in one Lua script (with the
//     table cap). Every replica keeps the last good copy in memory and checks the counter at most every
//     approvalSyncInterval (2 s), so an approval or a revocation on one replica reaches the others within about two
//     seconds, without a Redis round trip per routing decision.
//   - Signing key: at start every replica with the node listener writes its public key with SET NX. A replica whose
//     key differs from the stored one refuses to start, because nodes trust one public key and would reject every
//     command it signs (NIST SP 800-57: one key, distributed from a secrets manager, never through Redis).
//
// Security controls:
//   - Fail closed (CWE-636): a replica that cannot load the approvals at start does not start; when Redis stops
//     answering, the last good copy is used for at most approvalMaxStale (30 s), then no node counts as approved.
//   - Everything read back is checked again (validApproval, field key equals the record's peer id, size caps,
//     at most maxNodeApprovals records), so a tampered Redis record cannot approve a node with bad limits or a
//     made-up trust level (CWE-20, CWE-345).
//   - Bounded (CWE-770): the Lua script refuses a new entry when the hash already holds maxNodeApprovals.
//   - Only public data in Redis: approvals and the public key; never the private seed (CWE-321, CWE-256).
//   - Errors are logged without the connection URL (sanitizeRedisErr, CWE-532).
//
// Dependency: github.com/redis/go-redis/v9, already used by shared.go.
package gateway

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// approvalRecordMaxBytes bounds one approval record read from Redis (a real one is about 250 bytes; CWE-400).
const approvalRecordMaxBytes = 2 << 10

func (s *SharedState) approvalsKey() string    { return s.prefix + ":nodeappr" }
func (s *SharedState) approvalsVerKey() string { return s.prefix + ":nodeappr:ver" }
func (s *SharedState) nodeKeyKey() string      { return s.prefix + ":nodekey" }

// approvalPutLua stores one approval and raises the version counter, atomically.
// KEYS[1] the hash, KEYS[2] the counter; ARGV[1] peer id, ARGV[2] JSON, ARGV[3] the table cap.
// Returns -1 when the table is full (nothing changed), else the new version.
var approvalPutLua = redis.NewScript(`
if redis.call('HEXISTS', KEYS[1], ARGV[1]) == 0 and redis.call('HLEN', KEYS[1]) >= tonumber(ARGV[3]) then
  return -1
end
redis.call('HSET', KEYS[1], ARGV[1], ARGV[2])
return redis.call('INCR', KEYS[2])
`)

// approvalDelLua deletes one approval and raises the counter when there was one.
// Returns 0 when there was no approval, else the new version.
var approvalDelLua = redis.NewScript(`
if redis.call('HDEL', KEYS[1], ARGV[1]) == 0 then
  return 0
end
return redis.call('INCR', KEYS[2])
`)

// approvalImportLua adds approvals that are not in Redis yet (a replica's file at its first start with Redis), and
// raises the counter when it added any. ARGV: the cap, then peer id and JSON pairs. Returns the number added.
var approvalImportLua = redis.NewScript(`
local added = 0
local cap = tonumber(ARGV[1])
for i = 2, #ARGV, 2 do
  if redis.call('HEXISTS', KEYS[1], ARGV[i]) == 0 and redis.call('HLEN', KEYS[1]) < cap then
    redis.call('HSET', KEYS[1], ARGV[i], ARGV[i + 1])
    added = added + 1
  end
end
if added > 0 then redis.call('INCR', KEYS[2]) end
return added
`)

// errApprovalsFull is returned when the shared approval table already holds maxNodeApprovals entries.
var errApprovalsFull = errors.New("approval table is full")

// ApprovalsVersion returns the version counter of the shared approvals (0 before the first change).
func (s *SharedState) ApprovalsVersion() (int64, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	v, err := s.c.Get(ctx, s.approvalsVerKey()).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, perr := strconv.ParseInt(v, 10, 64)
	if perr != nil || n < 0 {
		return 0, errors.New("shared approvals: bad version counter")
	}
	return n, nil
}

// LoadApprovals reads every shared approval and the version it belongs to.
//
// SECURITY: each record is decoded strictly and checked like a record of the approvals file; one bad record fails
// the whole load (as a bad file stops start-up), so a tampered entry can never be half applied (CWE-20, CWE-636).
func (s *SharedState) LoadApprovals() (map[string]nodeApproval, int64, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	// One MULTI so the records and the counter belong together (a change in between raises the counter after).
	pipe := s.c.TxPipeline()
	verCmd := pipe.Get(ctx, s.approvalsVerKey())
	allCmd := pipe.HGetAll(ctx, s.approvalsKey())
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, 0, err
	}
	var ver int64
	if v, err := verCmd.Result(); err == nil {
		n, perr := strconv.ParseInt(v, 10, 64)
		if perr != nil || n < 0 {
			return nil, 0, errors.New("shared approvals: bad version counter")
		}
		ver = n
	}
	raw, err := allCmd.Result()
	if err != nil {
		return nil, 0, err
	}
	if len(raw) > maxNodeApprovals {
		return nil, 0, fmt.Errorf("shared approvals: more than %d records", maxNodeApprovals)
	}
	out := make(map[string]nodeApproval, len(raw))
	for peer, rec := range raw {
		var a nodeApproval
		if len(rec) > approvalRecordMaxBytes || json.Unmarshal([]byte(rec), &a) != nil || a.PeerID != peer || !validApproval(a) {
			return nil, 0, errors.New("shared approvals: an invalid record") // never the record itself (CWE-532)
		}
		out[peer] = a
	}
	return out, ver, nil
}

// PutApproval stores a (already validated by the caller) and returns the new version.
func (s *SharedState) PutApproval(a nodeApproval) (int64, error) {
	b, err := json.Marshal(a)
	if err != nil {
		return 0, err
	}
	ctx, cancel := s.ctx()
	defer cancel()
	n, err := approvalPutLua.Run(ctx, s.c, []string{s.approvalsKey(), s.approvalsVerKey()}, a.PeerID, string(b), maxNodeApprovals).Int64()
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, errApprovalsFull
	}
	return n, nil
}

// DeleteApproval removes peerID's approval; found=false when there was none.
func (s *SharedState) DeleteApproval(peerID string) (found bool, ver int64, err error) {
	ctx, cancel := s.ctx()
	defer cancel()
	n, err := approvalDelLua.Run(ctx, s.c, []string{s.approvalsKey(), s.approvalsVerKey()}, peerID).Int64()
	if err != nil {
		return false, 0, err
	}
	return n > 0, n, nil
}

// ImportApprovals adds the given approvals where Redis has none for that peer yet (Redis wins on conflict) and
// returns how many were added.
func (s *SharedState) ImportApprovals(list []nodeApproval) (int, error) {
	if len(list) == 0 {
		return 0, nil
	}
	args := []any{maxNodeApprovals}
	for _, a := range list {
		b, err := json.Marshal(a)
		if err != nil {
			return 0, err
		}
		args = append(args, a.PeerID, string(b))
	}
	ctx, cancel := s.ctx()
	defer cancel()
	n, err := approvalImportLua.Run(ctx, s.c, []string{s.approvalsKey(), s.approvalsVerKey()}, args...).Int64()
	return int(n), err
}

// errNodeKeyMismatch: another replica of this deployment signs node commands with a different key.
var errNodeKeyMismatch = errors.New("another gateway replica of this deployment (same GATEWAY_REDIS_PREFIX) signs node " +
	"commands with a different key: give every replica the same GATEWAY_NODE_KEY_FILE (from a secrets manager); after a " +
	"planned key change, delete the Redis key <prefix>:nodekey once")

// ClaimNodeKey records pubHex (64 hex) as the deployment's node command-signing key, or checks it against the one
// already recorded.
//
// SECURITY: only the public key goes to Redis (CWE-321). A mismatch is an error, so the replica does not start
// and cannot sign commands that nodes reject (NIST SP 800-57, fail closed CWE-636).
func (s *SharedState) ClaimNodeKey(pubHex string) error {
	if b, err := hex.DecodeString(pubHex); err != nil || len(b) != 32 {
		return errors.New("node public key must be 64 hex characters")
	}
	ctx, cancel := s.ctx()
	defer cancel()
	set, err := s.c.SetNX(ctx, s.nodeKeyKey(), pubHex, 0).Result()
	if err != nil {
		return err
	}
	if set {
		return nil
	}
	cur, err := s.c.Get(ctx, s.nodeKeyKey()).Result()
	if err != nil {
		return err
	}
	if cur != pubHex {
		return errNodeKeyMismatch
	}
	return nil
}
