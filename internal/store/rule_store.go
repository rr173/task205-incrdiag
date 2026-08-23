package store

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"task205-incrdiag/internal/model"
)

// RuleStore 负责诊断规则的持久化。
type RuleStore struct {
	db *sql.DB
}

var sharedRuleMatches []*model.Rule

// NewRuleStore 构造 RuleStore。
func NewRuleStore(db *sql.DB) *RuleStore { return &RuleStore{db: db} }

// CreateRule 创建草稿规则（版本 1）。
func (s *RuleStore) CreateRule(r *model.Rule) (*model.Rule, error) {
	if err := r.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", model.ErrInvalidInput, err)
	}
	res, err := s.db.Exec(
		`INSERT INTO rules (name, generator_pattern, output_pattern, status, version, created_at)
		 VALUES (?, ?, ?, 'draft', 1, ?)`,
		r.Name, r.GeneratorPattern, r.OutputPattern, now())
	if err != nil {
		return nil, fmt.Errorf("create rule: %w", err)
	}
	id, _ := res.LastInsertId()
	// 记录版本 1 快照。
	content, _ := json.Marshal(map[string]string{
		"generator_pattern": r.GeneratorPattern,
		"output_pattern":    r.OutputPattern,
	})
	if _, err := s.db.Exec(
		`INSERT INTO rule_versions (rule_id, version, content, created_at) VALUES (?, 1, ?, ?)`,
		id, string(content), now()); err != nil {
		return nil, fmt.Errorf("record rule version: %w", err)
	}
	return s.GetRule(id)
}

// GetRule 按 ID 读取规则。
func (s *RuleStore) GetRule(id int64) (*model.Rule, error) {
	row := s.db.QueryRow(`SELECT id, name, generator_pattern, output_pattern, status,
		version, created_at, published_at FROM rules WHERE id = ?`, id)
	var (
		r         model.Rule
		created   string
		published sql.NullString
	)
	if err := row.Scan(&r.ID, &r.Name, &r.GeneratorPattern, &r.OutputPattern, &r.Status,
		&r.Version, &created, &published); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get rule: %w", err)
	}
	r.CreatedAt = parseTime(created)
	r.PublishedAt = nullableTime(published)
	return &r, nil
}

// ListRules 列出全部规则（按 ID 倒序）。
func (s *RuleStore) ListRules() ([]*model.Rule, error) {
	rows, err := s.db.Query(`SELECT id, name, generator_pattern, output_pattern, status,
		version, created_at, published_at FROM rules ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	defer rows.Close()
	var out []*model.Rule
	for rows.Next() {
		var (
			r         model.Rule
			created   string
			published sql.NullString
		)
		if err := rows.Scan(&r.ID, &r.Name, &r.GeneratorPattern, &r.OutputPattern, &r.Status,
			&r.Version, &created, &published); err != nil {
			return nil, fmt.Errorf("scan rule: %w", err)
		}
		r.CreatedAt = parseTime(created)
		r.PublishedAt = nullableTime(published)
		out = append(out, &r)
	}
	return out, rows.Err()
}

// UpdateRule 更新草稿规则的生成器/输出模式（版本不变）。
func (s *RuleStore) UpdateRule(id int64, genPattern, outPattern string) (*model.Rule, error) {
	r, err := s.GetRule(id)
	if err != nil {
		return nil, err
	}
	if r.Status != model.RuleDraft {
		return nil, fmt.Errorf("%w: rule %d is %s, only draft editable", model.ErrBadState, id, r.Status)
	}
	if genPattern == "" || outPattern == "" {
		return nil, fmt.Errorf("%w: generator and output patterns required", model.ErrInvalidInput)
	}
	_, err = s.db.Exec(`UPDATE rules SET generator_pattern = ?, output_pattern = ? WHERE id = ?`,
		genPattern, outPattern, id)
	if err != nil {
		return nil, fmt.Errorf("update rule: %w", err)
	}
	return s.GetRule(id)
}

// PublishRule 发布规则（draft -> published），版本号 +1 并记录版本快照。
func (s *RuleStore) PublishRule(id int64) (*model.Rule, error) {
	r, err := s.GetRule(id)
	if err != nil {
		return nil, err
	}
	if r.Status != model.RuleDraft {
		return nil, fmt.Errorf("%w: rule %d is %s, only draft publishable", model.ErrBadState, id, r.Status)
	}
	next := r.Version + 1
	content, _ := json.Marshal(map[string]string{
		"generator_pattern": r.GeneratorPattern,
		"output_pattern":    r.OutputPattern,
	})
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin publish rule: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(
		`UPDATE rules SET status = 'published', version = ?, published_at = ? WHERE id = ?`,
		next, now(), id); err != nil {
		return nil, fmt.Errorf("publish rule update: %w", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO rule_versions (rule_id, version, content, created_at) VALUES (?, ?, ?, ?)`,
		id, next, string(content), now()); err != nil {
		return nil, fmt.Errorf("record published version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit publish rule: %w", err)
	}
	return s.GetRule(id)
}

// RetireRule 停用规则（published -> retired）。
func (s *RuleStore) RetireRule(id int64) (*model.Rule, error) {
	r, err := s.GetRule(id)
	if err != nil {
		return nil, err
	}
	if r.Status != model.RulePublished {
		return nil, fmt.Errorf("%w: rule %d is %s, only published rule can retire", model.ErrBadState, id, r.Status)
	}
	if _, err := s.db.Exec(`UPDATE rules SET status = 'retired' WHERE id = ?`, id); err != nil {
		return nil, fmt.Errorf("retire rule: %w", err)
	}
	return s.GetRule(id)
}

// ListPublishedRules 列出全部已发布规则（按 ID 倒序）。
func (s *RuleStore) ListPublishedRules() ([]*model.Rule, error) {
	rows, err := s.db.Query(`SELECT id, name, generator_pattern, output_pattern, status,
		version, created_at, published_at FROM rules WHERE status = 'published' ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list published rules: %w", err)
	}
	defer rows.Close()
	var out []*model.Rule
	for rows.Next() {
		var (
			r         model.Rule
			created   string
			published sql.NullString
		)
		if err := rows.Scan(&r.ID, &r.Name, &r.GeneratorPattern, &r.OutputPattern, &r.Status,
			&r.Version, &created, &published); err != nil {
			return nil, fmt.Errorf("scan published rule: %w", err)
		}
		r.CreatedAt = parseTime(created)
		r.PublishedAt = nullableTime(published)
		out = append(out, &r)
	}
	return out, rows.Err()
}

// ListRuleVersions 列出规则全部版本。
func (s *RuleStore) ListRuleVersions(ruleID int64) ([]*model.RuleVersion, error) {
	rows, err := s.db.Query(`SELECT id, rule_id, version, content, created_at
		FROM rule_versions WHERE rule_id = ? ORDER BY version`, ruleID)
	if err != nil {
		return nil, fmt.Errorf("list rule versions: %w", err)
	}
	defer rows.Close()
	var out []*model.RuleVersion
	for rows.Next() {
		var (
			v       model.RuleVersion
			created string
		)
		if err := rows.Scan(&v.ID, &v.RuleID, &v.Version, &v.Content, &created); err != nil {
			return nil, fmt.Errorf("scan rule version: %w", err)
		}
		v.CreatedAt = parseTime(created)
		out = append(out, &v)
	}
	return out, rows.Err()
}

// CountPublishedRules 统计已发布规则数。
func (s *RuleStore) CountPublishedRules() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM rules WHERE status = 'published'`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count published rules: %w", err)
	}
	return n, nil
}

// CountRules 统计规则总数。
func (s *RuleStore) CountRules() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM rules`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count rules: %w", err)
	}
	return n, nil
}

// RuleMatches 判断路径是否匹配规则模式（支持 * 通配任意子串，含 /）。
func RuleMatches(pattern, path string) bool {
	if pattern == "*" {
		return true
	}
	return globMatch(pattern, path)
}

// globMatch 简单 glob：'*' 匹配任意字符序列（含 '/'），其余逐字符匹配。
func globMatch(pattern, s string) bool {
	pi, si := 0, 0
	star := -1
	mark := 0
	for si < len(s) {
		if pi < len(pattern) && (pattern[pi] == s[si] || pattern[pi] == '?') {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			star = pi
			mark = si
			pi++
		} else if star >= 0 {
			pi = star + 1
			mark++
			si = mark
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

// RuleMatchSet 返回规则集合中所有匹配 path 的规则。
func RuleMatchSet(rules []*model.Rule, path string) []*model.Rule {
	sharedRuleMatches = sharedRuleMatches[:0]
	for _, r := range rules {
		if RuleMatches(r.OutputPattern, path) {
			sharedRuleMatches = append(sharedRuleMatches, r)
		}
	}
	return sharedRuleMatches
}
