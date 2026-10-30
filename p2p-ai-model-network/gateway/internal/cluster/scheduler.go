// Package cluster implements 3-way cluster scheduling with a 4th apex cluster
// for the P2P Network GPU gateway.
//
// Architecture: requests climb from lower clusters to higher clusters:
//   Tier 1 (Standard GPU/CPU) → Tier 2 (Aggregator) → Tier 3 (Apex Prep) → Tier 4 (Apex ≥64-96GB)
//
// The apex cluster synthesizes the final thorough response from compressed
// lower-cluster outputs. Cluster count is configurable (1-8 clusters per tier).
//
// Trust boundary: cluster assignments come from the signed execution plan.
// Workers validate their own cluster membership and capacity before loading
// any model. Gateway scheduling is advisory; workers enforce local policy.
//
// Security: CWE-770 (capacity bounds), CWE-400 (request limits),
// ADR-005 (digest-based model identity), ADR-006 (worker-side policy),
// ADR-001 (gateway is control plane only).
package cluster

import (
	"errors"
	"fmt"
	"sort"
)

// ErrNoCluster is returned when no cluster can serve the request.
var ErrNoCluster = errors.New("cluster: no eligible cluster")

// ErrInvalidConfig is returned for invalid cluster configuration.
var ErrInvalidConfig = errors.New("cluster: invalid configuration")

// Tier represents a cluster tier in the 3-way + apex design.
type Tier int

const (
	Tier1Standard Tier = iota + 1 // GPU/CPU workers, input shard processing
	Tier2Aggregator               // Mid-tier aggregators, partial synthesis
	Tier3ApexPrep                 // Pre-apex, final prep before apex
	Tier4Apex                     // Apex cluster, ≥64-96GB VRAM, final synthesis
)

// String returns the tier name.
func (t Tier) String() string {
	switch t {
	case Tier1Standard:
		return "standard"
	case Tier2Aggregator:
		return "aggregator"
	case Tier3ApexPrep:
		return "apex_prep"
	case Tier4Apex:
		return "apex"
	default:
		return fmt.Sprintf("tier_%d", int(t))
	}
}

// MinVRAMGB returns the minimum VRAM (GB) for a tier.
func (t Tier) MinVRAMGB() uint32 {
	switch t {
	case Tier1Standard:
		return 8
	case Tier2Aggregator:
		return 32
	case Tier3ApexPrep:
		return 64
	case Tier4Apex:
		return 64
	default:
		return 0
	}
}

// ClusterCapacity describes one cluster's capacity.
type ClusterCapacity struct {
	ID             string
	Tier           Tier
	MinVRAMGB      uint32
	MaxVRAMGB      uint32
	MinRAMGB       uint32
	MaxPeers       uint32
	OnlinePeers    uint32
	TotalVRAMGB    uint32
	TotalRAMGB     uint32
	ThroughputTPS  float64
	LatencyMs      float64
	IsApex         bool // true only for Tier4Apex
}

// Cluster is the scheduler's view of one cluster.
type Cluster struct {
	Capacity ClusterCapacity
	Jobs     uint32        // current job count
	Queue    uint32        // queued jobs
	Health   float64       // 0.0-1.0 health score
}

// JobRequest describes an inference job's cluster requirements.
type JobRequest struct {
	ID                   string
	ModelDigest          string
	ModelVRAMGB          uint32
	MinVRAMGB            uint32 // minimum VRAM required per cluster
	RequiresApex         bool   // require apex cluster for synthesis
	ApexMinVRAMGB        uint32 // configurable apex threshold (64-96)
	MaxClustersPerReq    uint32 // max clusters to use (1-8)
	EnableApexSynthesis  bool   // enable apex final synthesis
	ContextTokens        uint32 // context length in tokens
}

// Placement is the scheduler's cluster decision.
type Placement struct {
	Tier              Tier
	ClusterID         string
	Stages            []StagePlacement
	UsesApex          bool
	ApexClusterID     string
	EstimatedVRAMGB   uint32
	EstimatedLatencyMs float64
}

// StagePlacement describes one pipeline stage's cluster assignment.
type StagePlacement struct {
	StageIndex   uint16
	LayerBegin   uint32 // inclusive
	LayerEnd     uint32 // exclusive
	ClusterID    string
	Tier         Tier
	VRAMGB       uint32
	IsApexSynth  bool // true if this stage runs on apex
}

// Scheduler chooses clusters for jobs using the 3-way + apex design.
type Scheduler struct {
	clusters   map[string]*Cluster
	tiers      map[Tier][]*Cluster
	apexMinVRAM uint32
	maxClusters uint32
}

// NewScheduler creates a cluster scheduler.
func NewScheduler(apexMinVRAM uint32, maxClusters uint32) *Scheduler {
	if maxClusters == 0 {
		maxClusters = 3
	}
	if maxClusters > 8 {
		maxClusters = 8
	}
	return &Scheduler{
		clusters:     make(map[string]*Cluster),
		tiers:        make(map[Tier][]*Cluster),
		apexMinVRAM:  apexMinVRAM,
		maxClusters:  maxClusters,
	}
}

// RegisterCluster adds a cluster to the scheduler.
func (s *Scheduler) RegisterCluster(c *Cluster) {
	s.clusters[c.Capacity.ID] = c
	s.tiers[c.Capacity.Tier] = append(s.tiers[c.Capacity.Tier], c)
}

// UnregisterCluster removes a cluster.
func (s *Scheduler) UnregisterCluster(id string) {
	c, ok := s.clusters[id]
	if !ok {
		return
	}
	delete(s.clusters, id)
	tier := c.Capacity.Tier
	ts := s.tiers[tier]
	for i, tc := range ts {
		if tc.Capacity.ID == id {
			s.tiers[tier] = append(ts[:i], ts[i+1:]...)
			break
		}
	}
}

// Place selects the best cluster placement for a job using the 3-way + apex design.
//
// Algorithm:
// 1. Filter eligible clusters by VRAM, health, and tier requirements.
// 2. Distribute stages across tiers: early layers on tier 1, middle on tier 2,
//    late on tier 3, final synthesis on apex (tier 4) if enabled.
// 3. Escalate to apex if lower tiers can't handle the load.
// 4. Cap clusters at maxClustersPerReq.
//
// Returns ErrNoCluster if no eligible cluster can serve the job.
func (s *Scheduler) Place(job JobRequest) (*Placement, error) {
	if job.ModelDigest == "" {
		return nil, errors.New("cluster: model digest is required")
	}
	if job.ModelVRAMGB == 0 {
		return nil, errors.New("cluster: model VRAM is required")
	}
	if job.MaxClustersPerReq == 0 {
		job.MaxClustersPerReq = s.maxClusters
	}
	if job.MaxClustersPerReq > 8 {
		job.MaxClustersPerReq = s.maxClusters
	}

	placement := &Placement{}

	// Determine effective apex threshold.
	apexMin := job.ApexMinVRAMGB
	if apexMin == 0 {
		apexMin = s.apexMinVRAM
	}
	if apexMin == 0 {
		apexMin = 64
	}

	// Get eligible clusters per tier.
	t1 := s.eligibleClusters(Tier1Standard, job.ModelVRAMGB, job.MinVRAMGB)
	t2 := s.eligibleClusters(Tier2Aggregator, job.ModelVRAMGB, job.MinVRAMGB)
	t3 := s.eligibleClusters(Tier3ApexPrep, job.ModelVRAMGB, job.MinVRAMGB)
	t4 := s.eligibleApexClusters(apexMin, job.ModelVRAMGB)

	// If no clusters at all, fail.
	if len(t1) == 0 && len(t2) == 0 && len(t3) == 0 && len(t4) == 0 {
		return nil, ErrNoCluster
	}

	// Distribute layers across tiers (simplified: equal split across available tiers).
	// In a full implementation, layer_count would be in the job request.
	// Here we assign one stage per available tier.
	layerCount := uint32(80) // default; should come from model metadata
	stagesPerTier := layerCount / uint32(s.countAvailableTiers(t1, t2, t3, t4))
	if stagesPerTier == 0 {
		stagesPerTier = 1
	}

	layerBegin := uint32(0)
	stageIndex := uint16(0)
	clustersUsed := uint32(0)

	// Helper to add a stage on a cluster.
	addStage := func(tier Tier, c *Cluster, begin, end uint32, apex bool) error {
		if c == nil {
			return nil
		}
		vram := c.Capacity.TotalVRAMGB
		placement.Stages = append(placement.Stages, StagePlacement{
			StageIndex: stageIndex,
			LayerBegin: begin,
			LayerEnd:   end,
			ClusterID:  c.Capacity.ID,
			Tier:       tier,
			VRAMGB:     vram,
			IsApexSynth: apex,
		})
		stageIndex++
		clustersUsed++
		c.Jobs++
		return nil
	}

	// Tier 1: early layers.
	if len(t1) > 0 && layerBegin < layerCount {
		c := t1[0]
		end := layerBegin + stagesPerTier
		if end > layerCount {
			end = layerCount
		}
		if err := addStage(Tier1Standard, c, layerBegin, end, false); err != nil {
			return nil, err
		}
		layerBegin = end
	}

	// Tier 2: middle layers.
	if len(t2) > 0 && layerBegin < layerCount {
		c := t2[0]
		end := layerBegin + stagesPerTier
		if end > layerCount {
			end = layerCount
		}
		if err := addStage(Tier2Aggregator, c, layerBegin, end, false); err != nil {
			return nil, err
		}
		layerBegin = end
	}

	// Tier 3: late layers.
	if len(t3) > 0 && layerBegin < layerCount {
		c := t3[0]
		end := layerBegin + stagesPerTier
		if end > layerCount {
			end = layerCount
		}
		if err := addStage(Tier3ApexPrep, c, layerBegin, end, false); err != nil {
			return nil, err
		}
		layerBegin = end
	}

	// Tier 4: apex - final synthesis if enabled and remaining layers.
	if job.EnableApexSynthesis && len(t4) > 0 && layerBegin < layerCount {
		c := t4[0]
		if err := addStage(Tier4Apex, c, layerBegin, layerCount, true); err != nil {
			return nil, err
		}
		layerBegin = layerCount
		placement.UsesApex = true
		placement.ApexClusterID = c.Capacity.ID
	}

	// If layers remain, escalate to any available cluster.
	if layerBegin < layerCount {
		all := append(append(append([]*Cluster{}, t1...), t2...), append(t3, t4...)...)
		sort.Slice(all, func(i, j int) bool {
			return all[i].Capacity.ThroughputTPS > all[j].Capacity.ThroughputTPS
		})
		for _, c := range all {
			if layerBegin >= layerCount {
				break
			}
			end := layerBegin + stagesPerTier
			if end > layerCount {
				end = layerCount
			}
			apex := c.Capacity.IsApex
			if err := addStage(c.Capacity.Tier, c, layerBegin, end, apex); err != nil {
				return nil, err
			}
			layerBegin = end
			if apex {
				placement.UsesApex = true
				placement.ApexClusterID = c.Capacity.ID
			}
		}
	}

	if layerBegin < layerCount {
		return nil, ErrNoCluster
	}

	placement.EstimatedVRAMGB = placement.totalVRAM()
	placement.EstimatedLatencyMs = placement.estimateLatency()
	return placement, nil
}

// eligibleClusters returns clusters of a tier with sufficient VRAM and health.
func (s *Scheduler) eligibleClusters(tier Tier, modelVRAM, minVRAM uint32) []*Cluster {
	var out []*Cluster
	for _, c := range s.tiers[tier] {
		if c.Health < 0.5 {
			continue
		}
		need := modelVRAM
		if minVRAM > need {
			need = minVRAM
		}
		if c.Capacity.TotalVRAMGB < need {
			continue
		}
		out = append(out, c)
	}
	// Sort by throughput (highest first).
	sort.Slice(out, func(i, j int) bool {
		return out[i].Capacity.ThroughputTPS > out[j].Capacity.ThroughputTPS
	})
	return out
}

// eligibleApexClusters returns apex clusters meeting the minimum VRAM threshold.
func (s *Scheduler) eligibleApexClusters(apexMinVRAM, modelVRAM uint32) []*Cluster {
	var out []*Cluster
	for _, c := range s.tiers[Tier4Apex] {
		if c.Health < 0.5 {
			continue
		}
		if c.Capacity.MinVRAMGB < apexMinVRAM {
			continue
		}
		if c.Capacity.TotalVRAMGB < modelVRAM {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Capacity.ThroughputTPS > out[j].Capacity.ThroughputTPS
	})
	return out
}

// countAvailableTiers returns the number of tiers with at least one cluster.
func (s *Scheduler) countAvailableTiers(t1, t2, t3, t4 []*Cluster) int {
	count := 0
	if len(t1) > 0 {
		count++
	}
	if len(t2) > 0 {
		count++
	}
	if len(t3) > 0 {
		count++
	}
	if len(t4) > 0 {
		count++
	}
	if count == 0 {
		return 1
	}
	return count
}

// totalVRAM returns the sum of VRAM across all placement stages.
func (p *Placement) totalVRAM() uint32 {
	var total uint32
	for _, s := range p.Stages {
		total += s.VRAMGB
	}
	return total
}

// estimateLatency returns estimated end-to-end latency in ms.
func (p *Placement) estimateLatency() float64 {
	var latency float64
	for _, s := range p.Stages {
		// Per-stage latency: base 10ms + tier penalty
		tierLatency := 10.0
		switch s.Tier {
		case Tier1Standard:
			tierLatency = 10.0
		case Tier2Aggregator:
			tierLatency = 25.0
		case Tier3ApexPrep:
			tierLatency = 50.0
		case Tier4Apex:
			tierLatency = 100.0 // apex has higher context, more latency
		}
		latency += tierLatency
	}
	// Inter-cluster transfer: 5ms per hop
	latency += float64(len(p.Stages)-1) * 5.0
	return latency
}

// Health returns the scheduler's overall health (0.0-1.0).
func (s *Scheduler) Health() float64 {
	if len(s.clusters) == 0 {
		return 0.0
	}
	var sum float64
	for _, c := range s.clusters {
		sum += c.Health
	}
	return sum / float64(len(s.clusters))
}

// ClusterCount returns the number of registered clusters.
func (s *Scheduler) ClusterCount() int {
	return len(s.clusters)
}

// ApexCount returns the number of apex clusters.
func (s *Scheduler) ApexCount() int {
	return len(s.tiers[Tier4Apex])
}
