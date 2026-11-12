// shared_modes_test.go: GATEWAY_REDIS_MODE (single, sentinel, cluster) for the shared state
// of gateway replicas (shared.go, config.go validateRedis).
//
// What it checks, without a Redis server: each mode builds the matching go-redis client;
// the URL cannot turn off TLS certificate checks (skip_verify is refused by validation and
// forced off by the client builder, CWE-295); with several hosts the TLS server name is
// cleared so each host is verified under its own name; plaintext needs every host on
// loopback (CWE-319); Sentinel needs master_name; errors never carry the password (CWE-532);
// and in cluster mode every key name carries the "{prefix}" hash tag. The same shared-state
// checks against a real Sentinel and a real Cluster run in shared_sched_redis_test.go
// (scripts/redis_modes_e2e.sh).
package gateway

import (
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestRedisModeValidation(t *testing.T) {
	cases := []struct {
		name, mode, url string
		insecure        bool
		ok              bool
	}{
		{"single default", "", "redis://127.0.0.1:6379/0", false, true},
		{"single explicit", "single", "rediss://u:s3cret@redis.example:6380/0", false, true},
		{"unknown mode", "replica", "redis://127.0.0.1:6379", false, false},
		{"single with addr", "single", "redis://127.0.0.1:6379?addr=127.0.0.1:6380", false, false},
		{"skip_verify single", "single", "rediss://u:s3cret@redis.example:6380?skip_verify=true", false, false},
		{"skip_verify sentinel", "sentinel", "rediss://s1.example:26379?master_name=m&skip_verify=true", false, false},
		{"skip_verify false is still refused", "single", "rediss://redis.example:6380?skip_verify=false", false, false},
		{"sentinel ok", "sentinel", "rediss://u:s3cret@s1.example:26379?master_name=m&addr=s2.example:26379", false, true},
		{"sentinel loopback plaintext", "sentinel", "redis://127.0.0.1:26379?master_name=m&addr=127.0.0.1:26380", false, true},
		{"sentinel without master", "sentinel", "rediss://s1.example:26379?addr=s2.example:26379", false, false},
		{"sentinel plaintext remote addr", "sentinel", "redis://127.0.0.1:26379?master_name=m&addr=s2.example:26379", false, false},
		{"sentinel plaintext dev", "sentinel", "redis://s1:26379?master_name=m&addr=s2:26379", true, true},
		{"cluster ok", "cluster", "rediss://u:s3cret@c1.example:7000?addr=c2.example:7001&addr=c3.example:7002", false, true},
		{"cluster loopback", "cluster", "redis://127.0.0.1:7000?addr=127.0.0.1:7001", false, true},
		{"cluster plaintext remote addr", "cluster", "redis://127.0.0.1:7000?addr=10.0.0.5:7001", false, false},
		{"cluster db 3", "cluster", "rediss://c1.example:7000/3", false, false},
		{"cluster bad addr", "cluster", "rediss://c1.example:7000?addr=nohostport", false, false},
	}
	for _, tc := range cases {
		c := DefaultConfig()
		c.AdminKey = adminKey
		c.RedisURL, c.RedisPrefix, c.RedisMode, c.AllowInsecureHTTP = tc.url, "p2pgw", tc.mode, tc.insecure
		err := c.Validate()
		if (err == nil) != tc.ok {
			t.Fatalf("%s: err=%v", tc.name, err)
		}
		if err != nil && strings.Contains(err.Error(), "s3cret") {
			t.Fatalf("%s: error leaks the password", tc.name)
		}
	}
}

func TestRedisClientPerMode(t *testing.T) {
	single, err := newRedisClient("rediss://u:s3cret@redis.example:6380/0?skip_verify=true", "single")
	if err != nil {
		t.Fatal(err)
	}
	defer single.Close()
	sc, isClient := single.(*redis.Client)
	if !isClient {
		t.Fatalf("single mode built %T", single)
	}
	// SECURITY: even if validation were bypassed, the URL cannot disable verification (CWE-295).
	if tc := sc.Options().TLSConfig; tc == nil || tc.InsecureSkipVerify || tc.MinVersion < 0x0303 || tc.ServerName != "redis.example" {
		t.Fatalf("single TLS config %+v", tc)
	}

	sent, err := newRedisClient("rediss://s1.example:26379?master_name=m&addr=s2.example:26379", "sentinel")
	if err != nil {
		t.Fatal(err)
	}
	defer sent.Close()
	if _, isClient := sent.(*redis.Client); !isClient { // a failover client is a *redis.Client
		t.Fatalf("sentinel mode built %T", sent)
	}

	cl, err := newRedisClient("rediss://c1.example:7000?addr=c2.example:7001", "cluster")
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	cc, isCluster := cl.(*redis.ClusterClient)
	if !isCluster {
		t.Fatalf("cluster mode built %T", cl)
	}
	o := cc.Options()
	if len(o.Addrs) != 2 {
		t.Fatalf("cluster seeds %v", o.Addrs)
	}
	// Several hosts: no fixed server name, so each node is verified under its own address.
	if tc := o.TLSConfig; tc == nil || tc.InsecureSkipVerify || tc.ServerName != "" || tc.MinVersion < 0x0303 {
		t.Fatalf("cluster TLS config %+v", tc)
	}

	for _, bad := range []struct{ url, mode string }{
		{"rediss://s1.example:26379", "sentinel"},            // no master_name
		{"rediss://c1.example:7000?bogus=1", "cluster"},      // unknown option
		{"rediss://u:s3cret@redis.example:6380/x", "single"}, // bad database
		{"rediss://redis.example:6380", "replica"},
	} {
		c, err := newRedisClient(bad.url, bad.mode)
		if err == nil {
			_ = c.Close()
			t.Fatalf("%s %s accepted", bad.mode, bad.url)
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Fatal("client error leaks the password")
		}
	}
}

// TestRedisClusterHashTag: in cluster mode every key name starts with "{prefix}" (the prefix
// NewSharedState stores comes from clusterPrefix); other modes keep the existing names.
func TestRedisClusterHashTag(t *testing.T) {
	s := newSharedStateFromClient(nil, clusterPrefix(redisModeCluster, "p2pgw"))
	for _, k := range []string{s.name("rl:ip", "x"), s.keysHash(), s.adminHash(), s.auditList("change"), s.usageHistKey(1)} {
		if !strings.HasPrefix(k, "{p2pgw}:") {
			t.Fatalf("key %q has no hash tag", k)
		}
	}
	if got := clusterPrefix(redisModeSingle, "p2pgw"); got != "p2pgw" {
		t.Fatalf("single prefix %q", got)
	}
	if got := clusterPrefix(redisModeSentinel, "p2pgw"); got != "p2pgw" {
		t.Fatalf("sentinel prefix %q", got)
	}
}
