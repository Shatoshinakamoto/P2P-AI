// Package cluster_test tests the cluster scheduler.
//
// Tests are written to run `go test ./...` on a machine with the Go toolchain.
package cluster

import (
	"testing"
)

func testCluster(id string, tier Tier, vram uint32, tps float64) *Cluster {
	return &Cluster{
		Capacity: ClusterCapacity{
			ID:           id,
			Tier:         tier,
			MinVRAMGB:    tier.MinVRAMGB(),
			MaxVRAMGB:    vram,
			TotalVRAMGB:  vram,
			ThroughputTPS: tps,
			Health:       1.0,
			IsApex:       tier == Tier4Apex,
		},
		Health: 1.0,
	}
}

func TestPlaceAcrossThreeTiers(t *testing.T) {
	s := NewScheduler(64, 3)
	s.RegisterCluster(testCluster("t1-a", Tier1Standard, 24, 50))
	s.RegisterCluster(testCluster("t2-a", Tier2Aggregator, 48, 80))
	s.RegisterCluster(testCluster("t3-a", Tier3ApexPrep, 80, 100))

	job := JobRequest{
		ID:               "j1",
		ModelDigest:      "sha256:" + string(make([]byte, 64)),
		ModelVRAMGB:      16,
		MinVRAMGB:        8,
		EnableApexSynthesis: false,
	}

	p, err := s.Place(job)
	if err != nil {
		t.Fatalf("expected placement, got %v", err)
	}
	if len(p.Stages) == 0 {
		t.Fatal("expected at least one stage")
	}
	if p.UsesApex {
		t.Fatal("apex should not be used when disabled")
	}
}

func TestPlaceWithApex(t *testing.T) {
	s := NewScheduler(64, 3)
	s.RegisterCluster(testCluster("t1-a", Tier1Standard, 24, 50))
	s.RegisterCluster(testCluster("t4-apex", Tier4Apex, 96, 120))
	s.tiers[Tier4Apex][0].Capacity.MinVRAMGB = 96

	job := JobRequest{
		ID:                    "j1",
		ModelDigest:           "sha256:" + string(make([]byte, 64)),
		ModelVRAMGB:           24,
		MinVRAMGB:             8,
		EnableApexSynthesis:   true,
		ApexMinVRAMGB:         64,
	}

	p, err := s.Place(job)
	if err != nil {
		t.Fatalf("expected placement, got %v", err)
	}
	if !p.UsesApex {
		t.Fatal("expected apex to be used")
	}
	if p.ApexClusterID != "t4-apex" {
		t.Fatalf("expected apex cluster t4-apex, got %s", p.ApexClusterID)
	}
}

func TestNoEligibleCluster(t *testing.T) {
	s := NewScheduler(64, 3)
	s.RegisterCluster(testCluster("t1-a", Tier1Standard, 8, 50))

	job := JobRequest{
		ID:                   "j1",
		ModelDigest:          "sha256:" + string(make([]byte, 64)),
		ModelVRAMGB:          24, // more than cluster has
		MinVRAMGB:            24,
		EnableApexSynthesis:  false,
	}

	_, err := s.Place(job)
	if err != ErrNoCluster {
		t.Fatalf("expected ErrNoCluster, got %v", err)
	}
}

func TestInvalidJob(t *testing.T) {
	s := NewScheduler(64, 3)
	_, err := s.Place(JobRequest{})
	if err == nil {
		t.Fatal("expected error for empty job")
	}
}

func TestSchedulerHealth(t *testing.T) {
	s := NewScheduler(64, 3)
	if s.Health() != 0.0 {
		t.Fatal("expected 0 health for empty scheduler")
	}
	s.RegisterCluster(testCluster("t1-a", Tier1Standard, 24, 50))
	s.RegisterCluster(testCluster("t1-b", Tier1Standard, 24, 50))
	s.tiers[Tier1Standard][1].Health = 0.5
	if s.Health() != 0.75 {
		t.Fatalf("expected 0.75 health, got %f", s.Health())
	}
}

func TestMaxClustersCap(t *testing.T) {
	s := NewScheduler(64, 2)
	if s.maxClusters != 2 {
		t.Fatal("expected max clusters 2")
	}
	// Test that maxClusters > 8 is capped
	s2 := NewScheduler(64, 10)
	if s2.maxClusters != 8 {
		t.Fatalf("expected max clusters capped at 8, got %d", s2.maxClusters)
	}
}

func TestTierString(t *testing.T) {
	if Tier1Standard.String() != "standard" {
		t.Fatal("expected 'standard'")
	}
	if Tier4Apex.String() != "apex" {
		t.Fatal("expected 'apex'")
	}
}

func TestTierMinVRAMGB(t *testing.T) {
	if Tier4Apex.MinVRAMGB() != 64 {
		t.Fatal("expected apex min VRAM 64")
	}
	if Tier1Standard.MinVRAMGB() != 8 {
		t.Fatal("expected tier 1 min VRAM 8")
	}
}
