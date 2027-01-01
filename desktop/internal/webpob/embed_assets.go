package webpob

import (
	"io/fs"

	webpobapp "poe2-price-checker/web/webpob"
)

// embeddedWebPoB is the vendored WebPoB app/ tree baked into the binary.
// Catalog and passive-tree loaders must use this, never the process CWD.
func embeddedWebPoB() fs.FS {
	return webpobapp.Assets()
}

func resetWebPoBCatalogsForTest() {
	treeIdxMu.Lock()
	treeByID = nil
	classStartIDs = nil
	treeLoaded = false
	treeLoadErr = nil
	treeIdxMu.Unlock()
	gemMu.Lock()
	gemCatalog = nil
	gemByKey = nil
	uniqueCatalog = nil
	passiveCatalog = nil
	ascendCatalog = nil
	runeCatalog = nil
	contentByKey = nil
	contentLoaded = false
	gemMu.Unlock()
	resetBaseCatalogForTest()
	resetItemModCatalogForTest()
}
