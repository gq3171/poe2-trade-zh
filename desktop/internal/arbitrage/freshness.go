package arbitrage

import (
	"fmt"
	"time"
)

const (
	// DataNoteTW is attached to every decision: hourly VWAP is not a live quote.
	DataNoteTW = "這是已結束小時的歷史成交均價（VWAP），不是即時艾瓦掛單。"
	// StaleHourNoteTW is used when the snapshot hour is behind the latest completed UTC hour.
	StaleHourNoteTW = "這份行情不是目前已結束小時的資料，不要當成即時艾瓦報價，現在不要買。"
)

func latestCompletedHourUnix(now time.Time) int64 {
	return now.UTC().Truncate(time.Hour).Add(-time.Hour).Unix()
}

// HourSnapshotStale reports whether epoch is older than the latest completed UTC hour.
// Epoch 0 is unknown, not treated as stale.
func HourSnapshotStale(epoch int64, now time.Time) bool {
	if epoch <= 0 {
		return false
	}
	return epoch < latestCompletedHourUnix(now)
}

// FormatSnapshotHourTW labels the completed UTC hour the decision is based on.
func FormatSnapshotHourTW(epoch int64) string {
	if epoch <= 0 {
		return ""
	}
	t := time.Unix(epoch, 0).UTC()
	return fmt.Sprintf("UTC %s 已結束小時", t.Format("2006-01-02 15:04"))
}

// AnnotateSnapshotHour fills hour label, data note, and HourStale on the snapshot.
func AnnotateSnapshotHour(resp *SnapshotResponse, now time.Time) {
	if resp == nil {
		return
	}
	resp.HourLabelTW = FormatSnapshotHourTW(resp.SnapshotEpoch)
	// HourStale is only "this completed hour is behind the latest completed hour".
	// Cache fallback (resp.Stale) of the same hour is not a new hour and must not
	// be presented as a reason to cancel a still-profitable min trade.
	resp.HourStale = HourSnapshotStale(resp.SnapshotEpoch, now)
	if resp.HourStale {
		resp.DataNoteTW = StaleHourNoteTW
		if resp.HourLabelTW != "" {
			resp.DataNoteTW = fmt.Sprintf("依據 %s。%s", resp.HourLabelTW, StaleHourNoteTW)
		}
		return
	}
	resp.DataNoteTW = DataNoteTW
	if resp.HourLabelTW != "" {
		resp.DataNoteTW = fmt.Sprintf("依據 %s。%s", resp.HourLabelTW, DataNoteTW)
	}
}

func applySnapshotFreshnessToRecommendation(resp *SnapshotResponse) {
	if resp == nil {
		return
	}
	resp.Recommendation.SnapshotHourTW = resp.HourLabelTW
	resp.Recommendation.DataNoteTW = resp.DataNoteTW
	resp.Recommendation.HourStale = resp.HourStale
}
