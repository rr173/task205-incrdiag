package model

import "errors"

// 领域错误集合。HTTP 层据此映射状态码：
//   - ErrNotFound      -> 404
//   - ErrConflict      -> 409
//   - ErrInvalid       -> 400
//   - ErrBadState      -> 409
//   - ErrArchived      -> 409
//   - ErrCycle         -> 422
//   - ErrMissingBase   -> 409

var (
	// ErrNotFound 资源不存在。
	ErrNotFound = errors.New("not found")
	// ErrConflict 状态冲突（如重复创建、重复领取）。
	ErrConflict = errors.New("conflict")
	// ErrBadState 非法状态流转。
	ErrBadState = errors.New("bad state transition")
	// ErrArchived 快照已归档，禁止修改。
	ErrArchived = errors.New("snapshot archived")
	// ErrCycle 检测到循环生成边。
	ErrCycle = errors.New("cycle detected")
	// ErrMissingBase 缺少基线快照。
	ErrMissingBase = errors.New("missing baseline snapshot")
	// ErrInvalidInput 输入不合法（摘要格式错误等）。
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotComparable 快照未定稿，不可参与对比。
	ErrNotComparable = errors.New("snapshot not comparable")
)

// IsNotFound 判断是否为资源不存在错误。
func IsNotFound(err error) bool { return errors.Is(err, ErrNotFound) }

// IsConflict 判断是否为冲突错误。
func IsConflict(err error) bool { return errors.Is(err, ErrConflict) }

// IsInvalid 判断是否为非法输入错误（路径参数、请求体或字段校验失败）。
func IsInvalid(err error) bool { return errors.Is(err, ErrInvalidInput) }

// IsBadState 判断是否为非法状态流转错误。
func IsBadState(err error) bool { return errors.Is(err, ErrBadState) }

// IsArchived 判断是否为快照已归档错误。
func IsArchived(err error) bool { return errors.Is(err, ErrArchived) }
