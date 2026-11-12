package gateway

// test_matrix_tool_test.go -- test_matrix (test_matrix_tool.go): run_tests on the copy, then one run job per other
// Linux distribution with the project's version as inputs by reference; one entry per environment, no merged verdict;
// the other environments are not run when the copy's tree is not the version; Windows runners, a second runner of the
// copy's distribution and runners below the call's trust level are never used.

import (
	"strings"
	"sync"
	"testing"
)

// matrixNode attaches a fake node whose sandbox runner reports distro (and family) and takes inputs by reference. It
// answers every run_job with answer (nil: an honest pass) and records the bodies.
type matrixNode struct {
	f    *fakeNode
	mu   sync.Mutex
	jobs []Map
	got  []string // the input files' contents the node downloaded with the job's grant, in order
	fail bool     // answer with a failed step
}

func addMatrixNode(t *testing.T, ae *attachEnv, family, distro string) *matrixNode {
	t.Helper()
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	m := &matrixNode{f: f}
	rec := inputsRecord(8 << 20)
	plat := samplePlatform()
	plat["os"] = Map{"family": family, "distro": distro, "version": "1", "arch": "amd64"}
	rec["platform"] = plat
	f.setRunJob(func(b Map) Map {
		// Like a node: download every input with the job's grant before running.
		var got []string
		grant, _ := b["input_grant"].(string)
		refs, _ := b["inputs"].([]any)
		for _, x := range refs {
			if st, data := f.get("/v1/node/files/"+x.(Map)["file_id"].(string), f.token, grant); st == 200 {
				got = append(got, string(data))
			}
		}
		m.mu.Lock()
		m.jobs = append(m.jobs, b)
		m.got = append(m.got, got...)
		fail := m.fail
		m.mu.Unlock()
		res := evidenceFor(b, nil, "3 passed in 0.1s\n")
		if fail {
			s := res["result"].(Map)["evidence"].(Map)["steps"].([]any)[0].(Map)
			s["exit_code"], s["stdout"] = 1.0, "1 failed, 2 passed in 0.1s\n"
			res["result"].(Map)["evidence"].(Map)["status"] = "failed"
		}
		return res
	})
	f.sendCapsWith(Map{"sandbox": rec})
	return m
}

func (m *matrixNode) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.jobs)
}

func (m *matrixNode) last() Map {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobs[len(m.jobs)-1]
}

// matrixEnvs returns the entries of a test_matrix answer by environment prefix ("linux ubuntu", ...).
func matrixEnvs(t *testing.T, r resp) (st map[string]any, byEnv map[string]map[string]any) {
	t.Helper()
	st, _ = r.json["structured"].(map[string]any)
	byEnv = map[string]map[string]any{}
	for _, x := range st["environments"].([]any) {
		e := x.(map[string]any)
		env, _ := e["environment"].(string)
		byEnv[strings.Join(strings.Fields(env)[:2], " ")] = e
	}
	return st, byEnv
}

func TestTestMatrixAcrossDistributions(t *testing.T) {
	ae, _, sn, owner, viewer, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	ubuntu := addMatrixNode(t, ae, "linux", "ubuntu")
	rhel := addMatrixNode(t, ae, "linux", "rhel")
	// Never used: a second runner of the copy's distribution, and a Windows runner (the step is POSIX).
	debian2 := addMatrixNode(t, ae, "linux", "debian")
	win := addMatrixNode(t, ae, "windows", "windows")
	call := func(key string, args Map) resp {
		return ae.call("POST", toolPath(pid, "test_matrix"), key, Map{"arguments": args, "timeout_ms": 5000})
	}

	// SECURITY: the editor role, the run_tests argument rules and the argument allow-list (CWE-20, NIST AC-3).
	if r := call(viewer, Map{"framework": "pytest"}); r.status != 403 {
		t.Fatalf("viewer: %d %s", r.status, r.text)
	}
	if r := call(owner, Map{"framework": "bash"}); r.status != 400 {
		t.Fatalf("unknown framework: %d %s", r.status, r.text)
	}
	if r := call(owner, Map{"framework": "pytest", "argv": []any{"sh"}}); r.status != 400 {
		t.Fatalf("unknown argument: %d %s", r.status, r.text)
	}
	if n := sn.count() + ubuntu.count() + rhel.count(); n != 0 {
		t.Fatalf("a refused call sent %d jobs", n)
	}

	r := mustStatus(t, call(owner, Map{"framework": "pytest"}), 200, "test_matrix")
	st, envs := matrixEnvs(t, r)
	if r.json["tool"] != "test_matrix" || r.json["is_error"] != false || r.json["untrusted"] != true ||
		r.json["verification"] != "self_reported" || len(envs) != 3 {
		t.Fatalf("answer: %s", r.text)
	}
	cp, ub, rh := envs["linux debian"], envs["linux ubuntu"], envs["linux rhel"]
	if cp["tree"] != "copy" || cp["status"] != "succeeded" || ub["tree"] != "version 1" || ub["tested"] != true ||
		rh["status"] != "succeeded" || rh["exit_code"] != 0.0 {
		t.Fatalf("entries: %v", st["environments"])
	}
	if tests, _ := ub["tests"].(map[string]any); tests["passed"] != 3.0 {
		t.Fatalf("ubuntu test counts: %v", ub)
	}
	if len(st["tested_on"].([]any)) != 3 || len(st["not_tested_on"].([]any)) != 0 ||
		!strings.Contains(st["note"].(string), "do not merge them into one verdict") {
		t.Fatalf("summary: %v", st)
	}
	// SECURITY: no node name or peer id of the other environments in the answer (CWE-200).
	if strings.Contains(r.text, ubuntu.f.peer) || strings.Contains(r.text, rhel.f.peer) {
		t.Fatalf("peer ids leaked: %s", r.text)
	}

	// The copy got run_tests' job; each other distribution one run job with the same step and the version's files
	// by reference under a grant; the other runners none.
	if sn.count() != 1 || !strings.HasPrefix(sn.last()["job_id"].(string), "tool-") {
		t.Fatalf("copy jobs: %d", sn.count())
	}
	if debian2.count() != 0 || win.count() != 0 {
		t.Fatalf("a second debian runner or the Windows runner got a job: %d %d", debian2.count(), win.count())
	}
	for name, m := range map[string]*matrixNode{"ubuntu": ubuntu, "rhel": rhel} {
		if m.count() != 1 {
			t.Fatalf("%s: %d jobs", name, m.count())
		}
		job := m.last()
		refs, _ := job["inputs"].([]any)
		grant, _ := job["input_grant"].(string)
		if strings.Join(toolArgv(job), " ") != "python3 -m pytest -q -p no:cacheprovider" ||
			!strings.HasPrefix(job["job_id"].(string), "matrix-") || job["env"].(Map)["PYTHONDONTWRITEBYTECODE"] != "1" ||
			len(refs) != 1 || refs[0].(Map)["path"] != "a.txt" || grant == "" || job["workspace"] != nil {
			t.Fatalf("%s job: %v", name, job)
		}
		// The node read the project file with the grant during the job, and the grant was revoked when it ended.
		m.mu.Lock()
		got := strings.Join(m.got, "|")
		m.mu.Unlock()
		if got != "alpha\n" {
			t.Fatalf("%s: downloaded inputs %q", name, got)
		}
		if st, _ := m.f.get("/v1/node/files/"+refs[0].(Map)["file_id"].(string), m.f.token, grant); st != 403 {
			t.Fatalf("%s: the grant still opens the file after the job: %d", name, st)
		}
	}

	// One environment fails: its entry says so, the others stay as they were, and the call is an error result.
	rhel.mu.Lock()
	rhel.fail = true
	rhel.mu.Unlock()
	r = mustStatus(t, call(owner, Map{"framework": "pytest"}), 200, "test_matrix with a failure")
	_, envs = matrixEnvs(t, r)
	if r.json["is_error"] != true || envs["linux rhel"]["status"] != "failed" || envs["linux rhel"]["exit_code"] != 1.0 ||
		envs["linux ubuntu"]["status"] != "succeeded" || envs["linux debian"]["status"] != "succeeded" {
		t.Fatalf("failure: %s", r.text)
	}

	// The copy has changes that are not in a version: only the copy's environment is tested; the others are listed
	// with the reason and get no job.
	sn.mu.Lock()
	sn.manifest = strings.Repeat("e", 64)
	sn.mu.Unlock()
	before := ubuntu.count() + rhel.count()
	r = mustStatus(t, call(owner, Map{"framework": "pytest"}), 200, "test_matrix on a changed copy")
	st, envs = matrixEnvs(t, r)
	if ubuntu.count()+rhel.count() != before {
		t.Fatal("a changed copy's matrix sent jobs to the other environments")
	}
	if envs["linux ubuntu"]["tested"] != false || envs["linux ubuntu"]["reason"] != matrixCopyChanged ||
		envs["linux rhel"]["reason"] != matrixCopyChanged || len(st["tested_on"].([]any)) != 1 ||
		len(st["not_tested_on"].([]any)) != 2 || !strings.Contains(st["note"].(string), "Commit the changes") {
		t.Fatalf("changed copy: %s", r.text)
	}
}

func TestTestMatrixSingleEnvironment(t *testing.T) {
	ae, _, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	r := mustStatus(t, ae.call("POST", toolPath(pid, "test_matrix"), owner, Map{"arguments": Map{"framework": "go"}}), 200, "test_matrix")
	st, envs := matrixEnvs(t, r)
	if len(envs) != 1 || envs["linux debian"]["tree"] != "copy" || len(st["not_tested_on"].([]any)) != 0 ||
		!strings.Contains(st["note"].(string), "no other Linux environment exists") || sn.count() != 1 {
		t.Fatalf("single environment: %s", r.text)
	}
	if strings.Join(toolArgv(sn.last()), " ") != "go test ./..." {
		t.Fatalf("copy job: %v", sn.last())
	}
}

func TestTestMatrixTrustLevel(t *testing.T) {
	ae, _, _, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	ubuntu := addMatrixNode(t, ae, "linux", "ubuntu")
	// SECURITY: an admin lowers the ubuntu node to public; the owner's key needs trusted (the default), so the
	// project's files never go there (NIST AC-4). The environment is not even listed: no job could go there.
	ae.gw.attach.mu.Lock()
	id := ae.gw.attach.peers[ubuntu.f.peer].node.ID
	ae.gw.attach.mu.Unlock()
	eq(t, setTrust(ae.env, adminKey, id, "public").status, 200, "lower the ubuntu node")
	r := mustStatus(t, ae.call("POST", toolPath(pid, "test_matrix"), owner, Map{"arguments": Map{"framework": "pytest"}}), 200, "test_matrix")
	_, envs := matrixEnvs(t, r)
	if len(envs) != 1 || envs["linux ubuntu"] != nil || ubuntu.count() != 0 {
		t.Fatalf("a lower node was used or listed: %s (jobs %d)", r.text, ubuntu.count())
	}
}

func TestMatrixClip(t *testing.T) {
	short := strings.Repeat("a", 100)
	if matrixClip(short) != short {
		t.Fatal("short output was cut")
	}
	long := strings.Repeat("h", 3000) + strings.Repeat("m", 5000) + strings.Repeat("t", 3000)
	c := matrixClip(long)
	if !strings.HasPrefix(c, strings.Repeat("h", matrixOutHead)) || !strings.HasSuffix(c, strings.Repeat("t", matrixOutTail)) ||
		!strings.Contains(c, "[7000 bytes left out]") || len(c) > matrixOutHead+matrixOutTail+64 {
		t.Fatalf("clip: %d bytes, %q", len(c), c[matrixOutHead-10:matrixOutHead+40])
	}
}
