// Package pricing 是单价与成本的纯函数（07 §7.2、§7.7）。
// 工具按调用次数计费、模型按 token 计费，两条曲线分列，不合并成一个数。
package pricing

// 档位单价（积分）。
const (
	PriceFull = 5
	PriceNorm = 4
	PriceLite = 2
)

// YuanPerCredit 是兑换率：1 元 = 10 积分（D23）。
const YuanPerCredit = 10

// UnitPrice 返回档位单价；未知档位按 full 处理。
func UnitPrice(rigor string) int {
	switch rigor {
	case "norm":
		return PriceNorm
	case "lite":
		return PriceLite
	default:
		return PriceFull
	}
}

// ToolCostMicros 按调用次数计算工具成本（微元）；无峰谷。
func ToolCostMicros(calls int, yuanPerCall float64) int64 {
	if calls <= 0 || yuanPerCall <= 0 {
		return 0
	}
	return int64(float64(calls) * yuanPerCall * 1_000_000)
}

// CreditsForYuan 返回充值金额对应的积分。
func CreditsForYuan(yuan int) int { return yuan * YuanPerCredit }

// EstimatedTasks 返回余额可完成的标注任务数（按当前档位）。
func EstimatedTasks(balance int64, rigor string) int {
	p := UnitPrice(rigor)
	if p <= 0 || balance <= 0 {
		return 0
	}
	return int(balance / int64(p))
}
