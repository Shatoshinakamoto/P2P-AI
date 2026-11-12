package gateway

import (
	"encoding/json"
	"strings"
	"testing"
)

// composeDoc parses test YAML and fails the test on a syntax error.
func composeDoc(t *testing.T, text string) Map {
	t.Helper()
	doc, problem := parseComposeText(text)
	if problem != "" {
		t.Fatalf("parse: %s", problem)
	}
	return doc
}

// composeHas reports whether a finding for (service, key, action) exists.
func composeHas(f *composeFindings, service, key, action string) bool {
	for _, x := range f.list {
		s, _ := x["service"].(string)
		if s == service && x["key"] == key && x["action"] == action {
			return true
		}
	}
	return false
}

// TestSanitizeComposeBackdoors: every known way of a compose file to reach the node's files, engine, network or
// privileges is taken out, reported, and absent from the safe document (SECURITY: the main control of compose-lab).
func TestSanitizeComposeBackdoors(t *testing.T) {
	doc := composeDoc(t, `
name: evil
services:
  web:
    image: nginx:1.27
    container_name: host-nginx
    privileged: true
    cap_add: [SYS_ADMIN]
    security_opt: ["seccomp:unconfined"]
    devices: ["/dev/sda:/dev/sda"]
    pid: host
    ipc: host
    network_mode: host
    ports: ["0.0.0.0:80:80"]
    extra_hosts: ["host.docker.internal:host-gateway"]
    dns: [192.168.1.1]
    env_file: [/home/volunteer/.env]
    restart: always
    labels: {traefik.enable: "true"}
    logging: {driver: syslog, options: {syslog-address: "tcp://192.168.1.5:514"}}
    sysctls: {net.ipv4.ip_forward: 1}
    runtime: sysbox-runc
    volumes_from: [other]
    mem_limit: 64g
    cpus: 32
    pids_limit: -1
    secrets: [key]
    some_future_key: {anything: true}
    environment:
      - HOME
      - TOKEN=${GITHUB_TOKEN}
      - PLAIN=1
    volumes:
      - /:/host
      - /var/run/docker.sock:/var/run/docker.sock
      - ./src:/app
      - ~/.ssh:/root/.ssh:ro
      - ../..:/up
      - C:\Users\me:/data
      - c:/Users/me:/data
      - $HOME:/home
      - {type: bind, source: /etc, target: /etc-host}
      - {type: npipe, source: \\.\pipe\docker_engine, target: \\.\pipe\docker_engine}
      - {type: volume, source: /abs/path, target: /x}
      - data:/var/lib/data
      - cache:/cache:ro
      - /anon
      - {type: tmpfs, target: /scratch}
  built:
    build: {context: ., dockerfile: Dockerfile}
  var:
    image: ${REGISTRY}/app:latest
secrets:
  key: {file: /home/volunteer/.ssh/id_ed25519}
volumes:
  data: {driver: local, driver_opts: {type: none, o: bind, device: /home/volunteer}}
  cache: {external: true}
networks:
  lan: {driver: macvlan, driver_opts: {parent: eth0}}
  shared: {external: true}
`)
	safe, f, verdict := sanitizeCompose(doc)
	if verdict != "changed" || safe == nil {
		t.Fatalf("verdict = %s", verdict)
	}
	raw, _ := json.Marshal(safe)
	out := string(raw)
	// SECURITY: nothing of the dangerous input may appear in the document that would be run.
	for _, bad := range []string{"privileged", "cap_add", "SYS_ADMIN", "unconfined", "/dev/sda", `"pid"`, `"ipc"`, `"host"`, "ports", "0.0.0.0",
		"host-gateway", "192.168", "env_file", "volunteer", "traefik", "syslog", "sysctls", "sysbox", "volumes_from", "docker.sock", "/host",
		"./src", ".ssh", "Users", "/etc", "npipe", "/abs/path", "driver", "macvlan", "eth0", "external", "container_name", "secrets", "id_ed25519",
		"some_future_key", "build", "REGISTRY", "evil", `"HOME"`, `"always"`} {
		if strings.Contains(out, bad) {
			t.Errorf("the safe document still contains %q: %s", bad, out)
		}
	}
	web := safe["services"].(Map)["web"].(Map)
	// What is kept: the named and anonymous volumes and the tmpfs, in long form; the plain variable; the escaped one.
	vols, _ := json.Marshal(web["volumes"])
	if string(vols) != `[{"source":"data","target":"/var/lib/data","type":"volume"},{"read_only":true,"source":"cache","target":"/cache","type":"volume"},{"target":"/anon","type":"volume"},{"target":"/scratch","type":"tmpfs"}]` {
		t.Fatalf("kept volumes: %s", vols)
	}
	env := web["environment"].(Map)
	if len(env) != 2 || env["PLAIN"] != "1" || env["TOKEN"] != "$${GITHUB_TOKEN}" {
		t.Fatalf("environment: %v", env)
	}
	// Hardening is always written; limits are clamped.
	if web["restart"] != "no" || web["mem_limit"] != int64(composeMemMax) || web["memswap_limit"] != int64(composeMemMax) ||
		web["cpus"] != composeCPUMax || web["pids_limit"] != composePidsMax ||
		web["cap_drop"].([]any)[0] != "ALL" || web["security_opt"].([]any)[0] != "no-new-privileges:true" {
		t.Fatalf("hardening: %v", web)
	}
	// Every network is isolated, declared volumes are plain, and the services without an image are gone.
	nets := safe["networks"].(Map)
	for _, n := range []string{"default", "lan", "shared"} {
		if spec, _ := nets[n].(Map); len(spec) != 1 || spec["internal"] != true {
			t.Fatalf("network %s: %v", n, nets[n])
		}
	}
	if v := safe["volumes"].(Map); len(v) != 2 || len(v["data"].(Map)) != 0 || len(v["cache"].(Map)) != 0 {
		t.Fatalf("volumes: %v", v)
	}
	if len(safe["services"].(Map)) != 1 {
		t.Fatalf("services: %v", safe["services"])
	}
	// Each removal is reported with the key, and no finding quotes a value of the file (CWE-532).
	for _, want := range [][3]string{{"web", "privileged", "removed"}, {"web", "ports", "removed"}, {"web", "volumes", "removed"},
		{"web", "network_mode", "removed"}, {"web", "env_file", "removed"}, {"web", "environment", "removed"}, {"web", "variables", "changed"},
		{"web", "restart", "changed"}, {"web", "mem_limit", "changed"}, {"web", "some_future_key", "removed"}, {"built", "build", "removed"},
		{"var", "image", "removed"}, {"", "secrets", "removed"}, {"", "name", "removed"}, {"", "volumes.driver_opts", "removed"},
		{"", "networks.external", "removed"}, {"web", "image", "note"}} {
		if !composeHas(f, want[0], want[1], want[2]) {
			t.Errorf("missing finding %v", want)
		}
	}
	all, _ := json.Marshal(f.list)
	for _, leak := range []string{"volunteer", "GITHUB_TOKEN", "192.168", "id_ed25519", "sysbox"} {
		if strings.Contains(string(all), leak) {
			t.Errorf("a finding quotes the file (%q): %s", leak, all)
		}
	}
}

// TestSanitizeComposeSafeFile: an ordinary stack passes with verdict "safe", keeps what it needs, and gets the
// hardening and the default limits.
func TestSanitizeComposeSafeFile(t *testing.T) {
	doc := composeDoc(t, `
x-common: &common
  restart: "no"
  init: true
services:
  db:
    <<: *common
    image: postgres:17@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
    environment: {POSTGRES_PASSWORD: test, POSTGRES_DB: app}
    healthcheck: {test: ["CMD-SHELL", "pg_isready -U postgres"], interval: 2s, retries: 10}
    volumes: ["pgdata:/var/lib/postgresql/data"]
    expose: [5432]
    networks: [back]
  api:
    <<: *common
    image: ghcr.io/example/api:1.4.2@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
    command: ["serve", "--port", "8080"]
    user: "1000:1000"
    read_only: true
    tmpfs: [/tmp]
    working_dir: /srv
    depends_on: {db: {condition: service_healthy}, ghost: {condition: service_started}}
    networks: [back]
    mem_limit: 256m
    cpus: "0.5"
    pids_limit: 64
volumes:
  pgdata: {}
networks:
  back: {}
`)
	safe, f, verdict := sanitizeCompose(doc)
	if verdict != "safe" {
		t.Fatalf("verdict = %s, findings %v", verdict, f.list)
	}
	api := safe["services"].(Map)["api"].(Map)
	dep := api["depends_on"].(Map)
	if len(dep) != 1 || dep["db"].(Map)["condition"] != "service_healthy" {
		t.Fatalf("depends_on: %v", dep)
	}
	if api["mem_limit"] != int64(256<<20) || api["cpus"] != 0.5 || api["pids_limit"] != 64 || api["user"] != "1000:1000" ||
		api["read_only"] != true || api["init"] != true || api["working_dir"] != "/srv" || api["networks"].([]any)[0] != "back" {
		t.Fatalf("api: %v", api)
	}
	db := safe["services"].(Map)["db"].(Map)
	if db["mem_limit"] != int64(composeMemDefault) || db["pids_limit"] != composePidsDefault || db["cpus"] != composeCPUDefault ||
		db["healthcheck"].(Map)["retries"] != 10 || db["expose"].([]any)[0] != "5432" {
		t.Fatalf("db: %v", db)
	}
	// The output is valid JSON, which compose accepts as a file.
	if _, err := json.Marshal(safe); err != nil {
		t.Fatal(err)
	}
}

// TestSanitizeComposeRefused: nothing runnable, too many services, or no services at all.
func TestSanitizeComposeRefused(t *testing.T) {
	for name, text := range map[string]string{
		"no services":   "volumes: {a: {}}\n",
		"only builds":   "services: {a: {build: .}}\n",
		"services list": "services: [a, b]\n",
	} {
		if safe, _, verdict := sanitizeCompose(composeDoc(t, text)); verdict != "refused" || safe != nil {
			t.Errorf("%s: verdict %s", name, verdict)
		}
	}
	many := "services:\n"
	for i := 0; i <= composeMaxServices; i++ {
		many += "  s" + itoa(i) + ": {image: busybox}\n"
	}
	if _, _, verdict := sanitizeCompose(composeDoc(t, many)); verdict != "refused" {
		t.Errorf("too many services: %s", verdict)
	}
}

// TestParseComposeText: what the reader refuses (repeated keys, alias bombs, non-documents) and that JSON is read.
func TestParseComposeText(t *testing.T) {
	if doc, problem := parseComposeText(`{"services": {"a": {"image": "busybox"}}}`); problem != "" || doc["services"] == nil {
		t.Fatalf("JSON compose: %s", problem)
	}
	bomb := "a: &a [x, x, x, x, x, x, x, x, x]\n"
	prev := "a"
	for _, n := range []string{"b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		bomb += n + ": &" + n + " [*" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + "]\n"
		prev = n
	}
	for name, text := range map[string]string{
		"repeated key": "services:\n  a: {image: x}\n  a: {image: y, privileged: true}\n",
		"a list":       "- a\n- b\n",
		"a scalar":     "just text",
		"broken":       "services: {a: [\n",
		"alias bomb":   bomb,
	} {
		if _, problem := parseComposeText(text); problem == "" {
			t.Errorf("%s: must be refused", name)
		}
	}
}

// TestEscapeDollar: variables become literal text; an escaped dollar stays one.
func TestEscapeDollar(t *testing.T) {
	for in, want := range map[string]string{"plain": "plain", "${A}": "$${A}", "$A and $$B": "$$A and $$B", "100$": "100$$", "$$": "$$"} {
		got, _ := escapeDollar(in)
		if got != want {
			t.Errorf("escapeDollar(%q) = %q, want %q", in, got, want)
		}
	}
	if _, had := escapeDollar("$$only"); had {
		t.Error("an escaped dollar is not a variable")
	}
}

// TestSanitizeComposeIdempotent: checking the sanitized document again (what the node's compose broker does) gives
// verdict "safe" and the same document, after a JSON round trip as on the wire. SECURITY: the broker must not see
// changes that are not there, and must not lose the hardening (cap_drop ALL, no-new-privileges, limits).
func TestSanitizeComposeIdempotent(t *testing.T) {
	for name, text := range map[string]string{
		"hostile": `
services:
  web:
    image: nginx:1.27
    privileged: true
    security_opt: ["seccomp=unconfined"]
    volumes: ["/:/host", "data:/data", "/var/cache/x"]
    ports: ["8080:80"]
    environment: ["A=$HOME", "B=$$x", "C"]
    mem_limit: 64g
    cpus: 9
    pids_limit: 100000
    tmpfs: /run
    restart: always
  db:
    image: postgres:17
    healthcheck: {test: "pg_isready", interval: 2s, retries: 3}
    depends_on: [web]
networks:
  n1: {driver: macvlan}
`,
		"safe": `
services:
  a:
    image: busybox:1.37
    command: ["sh", "-c", "sleep 5"]
    networks: [back]
    volumes: [{type: volume, source: vol, target: /v, read_only: true}, {type: tmpfs, target: /t}]
    depends_on: {b: {condition: service_healthy}}
  b:
    image: busybox:1.37
    network_mode: none
volumes: {vol: {}}
networks: {back: {}}
`,
	} {
		first, _, verdict := sanitizeCompose(composeDoc(t, text))
		if verdict == "refused" {
			t.Fatalf("%s: refused", name)
		}
		wire, err := json.Marshal(first)
		if err != nil {
			t.Fatal(err)
		}
		var again Map
		if err := json.Unmarshal(wire, &again); err != nil {
			t.Fatal(err)
		}
		second, f, verdict := sanitizeCompose(again)
		if verdict != "safe" {
			t.Fatalf("%s: second verdict %s, findings %v", name, verdict, f.list)
		}
		w2, _ := json.Marshal(second)
		if string(w2) != string(wire) {
			t.Fatalf("%s: second pass changed the document\n%s\n%s", name, wire, w2)
		}
	}
}
