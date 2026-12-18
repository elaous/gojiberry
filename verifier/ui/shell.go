package ui

import (
	"strconv"
	"strings"
)

func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func OpensslCommands(signatureURL, timestampURL string) string {
	return "curl -o manifest.sig " + ShellQuote(signatureURL) + "\n" +
		"curl -o manifest.tsr " + ShellQuote(timestampURL) + "\n" +
		"openssl ts -verify -data manifest.sig -in manifest.tsr -CAfile <ca.pem> -untrusted <tsa.crt>"
}

func HumanBytes(n int64) string {
	const unit = 1 << 20
	if n < unit {
		return strconv.FormatInt(n>>10, 10) + " KiB"
	}
	return strconv.FormatInt(n>>20, 10) + " MiB"
}
