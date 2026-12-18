package ui

import (
	"embed"

	"github.com/elaous/gojiberry/i18n"
)

//go:embed packs/*.json
var packFS embed.FS

// English holds the source strings; packs translate them.
var English = map[string]string{
	"title":                                "Seal verifier",
	"intro":                                "Paste the address of a sealed video. This page checks its signature, timestamp and bytes in your browser. It uploads nothing.",
	"video.label":                          "Video URL",
	"verify":                               "Verify",
	"manual.summary":                       "Pointers typed by hand (used only when the video's own pointers are not found)",
	"manual.manifest":                      "Manifest URL",
	"manual.signature":                     "Signature URL",
	"manual.timestamp":                     "Timestamp URL",
	"manual.pubkey":                        "Public key URL",
	"manual.chunks":                        "Chunk list URL",
	"fp.label":                             "Expected signer fingerprint (SHA-256 of the public key, hex)",
	"fp.hint":                              "Optional. Get it from the signer by another route than this link.",
	"fp.fromLink":                          "This fingerprint came from the link you opened. It proves nothing unless you trust whoever sent the link.",
	"fp.caution":                           "The signature is checked against the public key found in the bundle. Anyone can seal any video with their own key: compare the signer fingerprint with one you trust.",
	"running":                              "Verifying…",
	"progress":                             "Hashed %s of %s",
	"verdict.ok":                           "Every check passed.",
	"verdict.fail":                         "At least one check failed. Do not rely on this video.",
	"layer.sealed":                         "Sealed and unchanged since the timestamp",
	"layer.sealedAt":                       "Sealed and unchanged since %s (time not authenticated here)",
	"layer.capture":                        "Recorded on an attested device",
	"layer.captureNote":                    "Device signature and attestation are not verified in the browser.",
	"limits":                               "Sealing proves that these exact bytes existed at the stated time, unchanged. It does not prove the video was captured honestly or that the scene is authentic, and it does not survive re-encoding: a transcoded copy is a new file.",
	"tsa.note":                             "This page does not validate the timestamp authority's certificate chain or the CMS signature. It only checks that the token's message imprint equals the SHA-256 of manifest.sig and shows the time the token states. To validate the token, run:",
	"playback.note":                        "Playback is the browser's own request for the video and is not the verified byte stream.",
	"share":                                "Link to this result",
	"method":                               "Discovery method",
	"status.pass":                          "pass",
	"status.fail":                          "fail",
	"status.skipped":                       "skipped",
	"status.unverified":                    "unverified",
	"check.discovery":                      "Bundle discovery",
	"check.manifest":                       "Manifest",
	"check.signature":                      "Signature",
	"check.signer":                         "Signer",
	"check.chunks":                         "Chunk list and Merkle root",
	"check.timestamp":                      "Timestamp",
	"check.video":                          "Video bytes",
	"check.capture":                        "Capture layer",
	"code.ok":                              "Matches.",
	"code.skipped":                         "Not run because an earlier check did not pass.",
	"code.no-bundle":                       "No bundle was found by any discovery method.",
	"code.fetch-failed":                    "The manifest could not be fetched.",
	"code.invalid":                         "The manifest is not valid.",
	"code.pointer-version-mismatch":        "The pointer's version differs from the manifest's.",
	"code.signature-unavailable":           "The signature file could not be fetched.",
	"code.pubkey-unavailable":              "The public key file could not be fetched.",
	"code.pubkey-invalid":                  "The public key file is not a valid Ed25519 key.",
	"code.verify-error":                    "The signature could not be checked.",
	"code.signature-invalid":               "The signature does not match the manifest and key.",
	"code.fingerprint-mismatch":            "The manifest's signer fingerprint differs from the public key's.",
	"code.expected-fingerprint-mismatch":   "The public key's fingerprint differs from the expected one.",
	"code.chunks-unavailable":              "The chunk list could not be fetched.",
	"code.chunks-length":                   "The chunk list has the wrong length.",
	"code.merkle-error":                    "The Merkle root could not be computed.",
	"code.chunks-hash-mismatch":            "The chunk list does not match the signed hash.",
	"code.merkle-root-mismatch":            "The Merkle root differs from the signed one.",
	"code.timestamp-unavailable":           "The timestamp file could not be fetched.",
	"code.timestamp-invalid":               "The timestamp response is not valid or not granted.",
	"code.imprint-mismatch":                "The timestamp covers different bytes than manifest.sig.",
	"code.imprint-ok-time-unauthenticated": "The imprint matches. The time is stated by the token and is not authenticated here.",
	"code.cancelled":                       "Cancelled.",
	"code.range-error":                     "A byte range of the video could not be read.",
	"code.size-mismatch":                   "The video's size differs from the manifest's.",
	"code.short-read":                      "The server returned fewer bytes than requested.",
	"code.chunk-mismatch":                  "One or more chunks differ from the signed list.",
	"code.sha256-mismatch":                 "The whole-file SHA-256 differs from the manifest's.",
	"code.capture-unverified":              "Shown as recorded. Not verified in the browser.",
	"code.capture-invalid":                 "The capture section is not valid.",
}

var Catalog = func() *i18n.Catalog {
	c := i18n.New()
	c.Fallback = "en"
	c.Add("en", English)
	entries, _ := packFS.ReadDir("packs")
	for _, e := range entries {
		if raw, err := packFS.ReadFile("packs/" + e.Name()); err == nil {
			_ = c.AddJSON(raw)
		}
	}
	return c
}()

func Text(lang, key string, args ...any) string {
	return Catalog.Text(lang, key, English[key], args...)
}
