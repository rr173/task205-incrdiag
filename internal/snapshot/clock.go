package snapshot

import (
	"time"
)

// timeNow 提供可注入的时钟（测试用）。
var timeNow = time.Now
