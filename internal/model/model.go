// Package model 定义编译器增量依赖失效诊断服务的领域实体与状态机。
package model

import (
	"fmt"
	"time"
)

// SnapshotStatus 构建快照生命周期状态。
type SnapshotStatus string

const (
	// SnapshotReceiving 快照正在接收文件与依赖登记，尚未定稿。
	SnapshotReceiving SnapshotStatus = "receiving"
	// SnapshotComparable 快照已定稿，可作为对比基线或头部。
	SnapshotComparable SnapshotStatus = "comparable"
	// SnapshotArchived 快照已归档，禁止任何修改，仅可查询。
	SnapshotArchived SnapshotStatus = "archived"
)

// FileKind 文件节点种类。
type FileKind string

const (
	// FileSource 普通源文件。
	FileSource FileKind = "source"
	// FileGenerated 由生成器/宏展开产生的文件。
	FileGenerated FileKind = "generated"
)

// FileState 文件节点在快照对比中的状态。
type FileState string

const (
	// FileStateUnchanged 前后快照摘要一致。
	FileStateUnchanged FileState = "unchanged"
	// FileStateChanged 前后快照摘要不一致或新增。
	FileStateChanged FileState = "changed"
	// FileStateMissing 旧快照存在而新快照缺失。
	FileStateMissing FileState = "missing"
	// FileStateGenerated 该文件为生成文件。
	FileStateGenerated FileState = "generated"
)

// EdgeKind 依赖边来源。
type EdgeKind string

const (
	// EdgeDeclared 工程师显式登记的导入依赖。
	EdgeDeclared EdgeKind = "declared"
	// EdgeInferred 由生成映射推断出的生成器依赖。
	EdgeInferred EdgeKind = "inferred"
)

// EdgeState 依赖边状态。
type EdgeState string

const (
	// EdgeActive 边正常参与传播。
	EdgeActive EdgeState = "active"
	// EdgeConfirmed 工程师确认该边存在（如确认误报后补登记）。
	EdgeConfirmed EdgeState = "confirmed"
	// EdgeInvalidated 该边已失效，不再参与传播。
	EdgeInvalidated EdgeState = "invalidated"
)

// DiagnosisStatus 诊断生命周期状态。
type DiagnosisStatus string

const (
	// DiagPending 待分析。
	DiagPending DiagnosisStatus = "pending"
	// DiagGapFound 发现缺失生成器边。
	DiagGapFound DiagnosisStatus = "gap_found"
	// DiagExplained 已解释（确认误报或补充生成器依赖）。
	DiagExplained DiagnosisStatus = "explained"
	// DiagClosed 已关闭。
	DiagClosed DiagnosisStatus = "closed"
)

// RuleStatus 规则生命周期状态。
type RuleStatus string

const (
	// RuleDraft 草稿，未生效。
	RuleDraft RuleStatus = "draft"
	// RulePublished 已发布，参与自动补边。
	RulePublished RuleStatus = "published"
	// RuleRetired 已停用。
	RuleRetired RuleStatus = "retired"
)

// Snapshot 构建快照：文件清单 + 依赖边 + 生成映射的不可变集合。
type Snapshot struct {
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	Status     SnapshotStatus `json:"status"`
	FileCount  int            `json:"file_count"`
	EdgeCount  int            `json:"edge_count"`
	GenCount   int            `json:"gen_count"`
	CreatedAt  time.Time      `json:"created_at"`
	FinalizedAt *time.Time    `json:"finalized_at,omitempty"`
	ArchivedAt *time.Time     `json:"archived_at,omitempty"`
}

// FileEntry 快照内单个文件节点。
type FileEntry struct {
	ID         int64     `json:"id"`
	SnapshotID int64     `json:"snapshot_id"`
	Path       string    `json:"path"`
	Kind       FileKind  `json:"kind"`
	Digest     string    `json:"digest"`
	Size       int64     `json:"size"`
	State      FileState `json:"state"`
	Imports    []string  `json:"imports,omitempty"`
}

// DepEdge 依赖边：From 依赖 To。
type DepEdge struct {
	ID         int64     `json:"id"`
	SnapshotID int64     `json:"snapshot_id"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Kind       EdgeKind  `json:"kind"`
	State      EdgeState `json:"state"`
	Reason     string    `json:"reason,omitempty"`
}

// GenMapping 生成文件映射：Output 由 Generator 生成。
type GenMapping struct {
	ID         int64  `json:"id"`
	SnapshotID int64  `json:"snapshot_id"`
	Output     string `json:"output"`
	Generator  string `json:"generator"`
	Declared   bool   `json:"declared"`
}

// ChangedFile 对比结果中的一个变更文件。
type ChangedFile struct {
	Path   string    `json:"path"`
	Kind   FileKind  `json:"kind"`
	State  FileState `json:"state"`
	OldDigest string `json:"old_digest,omitempty"`
	NewDigest string `json:"new_digest,omitempty"`
}

// Diagnosis 增量失效诊断：对比 base 与 head 快照，沿依赖边传播失效。
type Diagnosis struct {
	ID              int64           `json:"id"`
	BaseSnapshotID  int64           `json:"base_snapshot_id"`
	HeadSnapshotID  int64           `json:"head_snapshot_id"`
	Status          DiagnosisStatus `json:"status"`
	ChangedCount    int             `json:"changed_count"`
	Invalidated     int             `json:"invalidated"`
	MissingGenCount int             `json:"missing_gen_count"`
	FirstGapOutput  string          `json:"first_gap_output,omitempty"`
	FirstGapGen     string          `json:"first_gap_gen,omitempty"`
	Explanation     string          `json:"explanation,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	ClosedAt        *time.Time      `json:"closed_at,omitempty"`
}

// InvalidationPath 失效传播路径中的一个节点。
type InvalidationPath struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Hop    int    `json:"hop"`
	Via    string `json:"via,omitempty"`
}

// Rule 诊断规则：声明生成器到输出的补边规则。
type Rule struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	GeneratorPattern string     `json:"generator_pattern"`
	OutputPattern    string     `json:"output_pattern"`
	Status           RuleStatus `json:"status"`
	Version          int        `json:"version"`
	CreatedAt        time.Time  `json:"created_at"`
	PublishedAt      *time.Time `json:"published_at,omitempty"`
}

// RuleVersion 规则版本快照。
type RuleVersion struct {
	ID        int64     `json:"id"`
	RuleID    int64     `json:"rule_id"`
	Version   int       `json:"version"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// Stats 服务统计。
type Stats struct {
	Snapshots        int `json:"snapshots"`
	Comparable       int `json:"comparable"`
	Files            int `json:"files"`
	Edges            int `json:"edges"`
	GenMappings      int `json:"gen_mappings"`
	Diagnoses        int `json:"diagnoses"`
	OpenDiagnoses    int `json:"open_diagnoses"`
	Rules            int `json:"rules"`
	PublishedRules   int `json:"published_rules"`
}

// String 返回 SnapshotStatus 的可读形式。
func (s SnapshotStatus) String() string { return string(s) }

// String 返回 DiagnosisStatus 的可读形式。
func (d DiagnosisStatus) String() string { return string(d) }

// Validate 校验快照名。
func (s *Snapshot) Validate() error {
	if s.Name == "" {
		return ErrInvalid("snapshot name required")
	}
	return nil
}

// Validate 校验文件条目。
func (f *FileEntry) Validate() error {
	if f.Path == "" {
		return ErrInvalid("file path required")
	}
	if f.Kind != FileSource && f.Kind != FileGenerated {
		return ErrInvalid("file kind must be source or generated, got %q", f.Kind)
	}
	if f.Digest == "" {
		return ErrInvalid("file digest required for %s", f.Path)
	}
	if len(f.Digest) != 64 {
		return ErrInvalid("digest must be a sha256 hex (64 chars), got %d for %s", len(f.Digest), f.Path)
	}
	return nil
}

// Validate 校验依赖边。
func (e *DepEdge) Validate() error {
	if e.From == "" || e.To == "" {
		return ErrInvalid("dep edge requires from and to")
	}
	if e.From == e.To {
		return ErrInvalid("dep edge cannot be self-referential: %s", e.From)
	}
	return nil
}

// Validate 校验生成映射。
func (m *GenMapping) Validate() error {
	if m.Output == "" || m.Generator == "" {
		return ErrInvalid("gen mapping requires output and generator")
	}
	if m.Output == m.Generator {
		return ErrInvalid("gen mapping output cannot equal generator: %s", m.Output)
	}
	return nil
}

// Validate 校验规则。
func (r *Rule) Validate() error {
	if r.Name == "" {
		return ErrInvalid("rule name required")
	}
	if r.GeneratorPattern == "" || r.OutputPattern == "" {
		return ErrInvalid("rule requires generator and output patterns")
	}
	return nil
}

// ErrInvalid 构造参数校验错误，包裹 ErrInvalidInput 哨兵，
// 使 errors.Is(err, ErrInvalidInput) 对字段校验失败恒为真，
// HTTP 层据此映射为 400 Bad Request。
func ErrInvalid(format string, args ...interface{}) error {
	return fmt.Errorf("%w: "+format, append([]interface{}{ErrInvalidInput}, args...)...)
}
