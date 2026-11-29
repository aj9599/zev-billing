package services

import (
	_ "embed"
	"encoding/base64"
)

// LogoNone in bill_layouts.logo_data means "no logo on the invoice". An empty
// logo_data means "use the standard mein-zev.ch logo" (since 2.12.0).
const LogoNone = "none"

//go:embed assets/mein-zev-logo.png
var defaultLogoPNG []byte

// DefaultLogoDataURL is the standard mein-zev.ch logo shown on invoices when a
// building has not uploaded its own logo.
var DefaultLogoDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(defaultLogoPNG)

// invoiceLogo returns the image to print for a stored logo_data value:
// own logo, the standard logo for "", or nothing for LogoNone/invalid data.
func invoiceLogo(logoData string) string {
	switch logoData {
	case "":
		return DefaultLogoDataURL
	case LogoNone:
		return ""
	}
	return safeLogoDataURL(logoData)
}
