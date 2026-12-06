package extension

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/gosaz-dev/gosaz/admin"
)

//go:embed assets
var embeddedAssets embed.FS

// Extension returns the shop dashboard admin extension.
// It exposes a small sales-sparkline widget bundled as a plain ES module.
func Extension() (admin.Extension, error) {
	assets, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		return admin.Extension{}, fmt.Errorf("shop-dashboard assets: %w", err)
	}

	return admin.Extension{
		Name:    "shop-dashboard",
		Assets:  assets,
		Version: admin.ExtensionAPIVersion,
	}, nil
}
