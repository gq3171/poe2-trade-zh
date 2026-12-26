package ai

func applyVendorTrash(adv *Advice) {
	if adv == nil || !adv.VendorTrash {
		return
	}
	adv.QuickSell = "丟商店／分解"
	adv.Recommended = "不建議掛市集"
	adv.HighBall = "1 崇高石（清倉）"
}
